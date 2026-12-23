// Package application holds doctor's use case: audit a repository and report, as text or JSON, with
// doctor.sh's exit codes (0 no failures, 1 failures, 2 usage).
package application

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor/domain"
)

// Repos opens the repository to audit. abs is its absolute path as the report shows it.
type Repos interface {
	Open(ctx context.Context, dir string) (repo domain.Repo, abs string, err error)
	IsDir(dir string) bool
}

// Kits loads the kit doctor compares against. dir "" means the kit embedded in the binary.
type Kits interface {
	Load(dir string) (domain.Kit, error)
}

// Request is one doctor run: doctor.sh's command line.
type Request struct {
	KitDir  string
	WorkDir string // a relative dir is relative to this ("" = the current directory)
	Args    []string
	Stdout  io.Writer
	Stderr  io.Writer
}

// Service runs doctor.
type Service struct {
	repos Repos
	kits  Kits
}

// NewService wires the use case to its ports.
func NewService(r Repos, k Kits) *Service { return &Service{repos: r, kits: k} }

// Help is doctor's usage text.
const Help = `doctor: check whether a repo meets the agentic-project-standard, and say how to fix what doesn't.
Works on scaffolded repos and on existing repos you want to bring up to standard.

  doctor.sh [dir]            human-readable report
  doctor.sh --json [dir]     machine-readable report (for agents and CI)

Exit code: 0 = no failures (warnings allowed), 1 = at least one failure, 2 = usage error.
Read-only: it never changes the repo.
`

// Run audits a repository and returns the exit code.
func (s *Service) Run(ctx context.Context, r Request) int {
	asJSON, dir := false, "."
	for _, a := range r.Args {
		switch {
		case a == "--json":
			asJSON = true
		case a == "-h" || a == "--help":
			_, _ = io.WriteString(r.Stdout, Help) // nowhere left to report a failed write
			return 0
		case strings.HasPrefix(a, "-"):
			_, _ = fmt.Fprintf(r.Stderr, "doctor: unknown option %s\n", a)
			return 2
		default:
			dir = a
		}
	}
	local := dir
	if r.WorkDir != "" && !strings.HasPrefix(dir, "/") {
		local = r.WorkDir + "/" + dir
	}
	if !s.repos.IsDir(local) {
		_, _ = fmt.Fprintf(r.Stderr, "doctor: no such directory: %s\n", dir)
		return 2
	}
	kit, err := s.kits.Load(r.KitDir)
	if err != nil {
		_, _ = fmt.Fprintf(r.Stderr, "doctor: loading the kit: %v\n", err)
		return 2
	}
	repo, abs, err := s.repos.Open(ctx, local)
	if err != nil {
		_, _ = fmt.Fprintf(r.Stderr, "doctor: %v\n", err)
		return 2
	}
	rep := domain.Run(repo, kit)
	var b bytes.Buffer
	if asJSON {
		WriteJSON(&b, rep)
	} else {
		WriteText(&b, rep, abs)
	}
	if _, err := r.Stdout.Write(b.Bytes()); err != nil {
		_, _ = fmt.Fprintf(r.Stderr, "doctor: writing the report: %v\n", err)
		return 2
	}
	if rep.Count(domain.Fail) > 0 {
		return 1
	}
	return 0
}

// jstr escapes a string for the report: backslash and quote escaped, newlines dropped (as doctor.sh
// does), other control characters escaped.
func jstr(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '"':
			b.WriteString(`\"`)
		case r == '\n':
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// WriteJSON prints the report as one line of JSON, in doctor.sh's shape.
func WriteJSON(w *bytes.Buffer, rep *domain.Report) {
	iac := rep.IAC
	if iac == "" {
		iac = "none"
	}
	fmt.Fprintf(w, `{"standard_version": "%s", "project_version": "%s", "scaffolded": %t, "lang": "%s", "iac": "%s", "profile": "%s", "summary": {"pass": %d, "fail": %d, "warn": %d, "skip": %d}, "checks": [`,
		jstr(rep.StandardVersion), jstr(rep.ProjectVersion), rep.Scaffolded, jstr(rep.Lang), jstr(iac), jstr(rep.Profile),
		rep.Count(domain.Pass), rep.Count(domain.Fail), rep.Count(domain.Warn), rep.Count(domain.Skip))
	for i, c := range rep.Checks {
		if i > 0 {
			w.WriteString(", ")
		}
		fmt.Fprintf(w, `{"id": "%s", "status": "%s", "detail": "%s", "fix": "%s"}`, c.ID, c.Status, jstr(c.Detail), jstr(c.Fix))
	}
	w.WriteString("]}\n")
}

// WriteText prints the human-readable report.
func WriteText(w *bytes.Buffer, rep *domain.Report, dir string) {
	fmt.Fprintf(w, "agentic-project-standard doctor (standard v%s) — %s\n", rep.StandardVersion, dir)
	marks := map[string]string{domain.Pass: "ok  ", domain.Fail: "FAIL", domain.Warn: "warn"}
	for _, c := range rep.Checks {
		mark, ok := marks[c.Status]
		if !ok {
			mark = "skip"
		}
		fmt.Fprintf(w, "  %s  %-16s %s\n", mark, c.ID, c.Detail)
		if c.Status != domain.Pass && c.Fix != "" {
			fmt.Fprintf(w, "        fix: %s\n", c.Fix)
		}
	}
	fmt.Fprintf(w, "Result: %d passed, %d failed, %d warnings\n", rep.Count(domain.Pass), rep.Count(domain.Fail), rep.Count(domain.Warn))
}
