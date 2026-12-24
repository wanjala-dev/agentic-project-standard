// Package application holds the scaffolding use case: resolve the choices, plan, render and write a
// project from the kit's manifests, and report what was done. Its ports are the kit's files, the
// project's filesystem and git.
package application

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/domain"
)

// KitSource loads a kit. dir "" means the kit embedded in the binary.
type KitSource interface {
	Load(dir string) (*domain.Kit, error)
}

// Target is the filesystem the project is written to.
type Target interface {
	Exists(path string) bool
	IsDir(path string) bool
	Abs(path string) (string, error)
	MkdirAll(path string) error
	WriteNew(path string, data []byte, mode fs.FileMode) error // fails if path exists
	ReadFile(path string) ([]byte, error)
	Replace(path string, data []byte, mode fs.FileMode) error // atomically: the stamp, and nothing else
}

// VCS initializes the project's repository.
type VCS interface {
	TopLevel(ctx context.Context, dir string) (string, bool)
	Init(ctx context.Context, dir string) error
	// DeletedSince returns the paths (relative to dir) deleted from dir in the commits after the one that
	// first added the file at rel: what the project deleted after it was scaffolded. Empty without git,
	// commits or that file.
	DeletedSince(ctx context.Context, dir, rel string) map[string]bool
}

// Request is one scaffold run: scaffold.sh's command line and the terminal it runs on.
type Request struct {
	KitDir        string // "" = the embedded kit
	WorkDir       string // a relative target is relative to this ("" = the current directory)
	Args          []string
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	StdinTerminal bool   // prompts are shown only on a terminal, as bash's read -p does
	Revision      string // the VCS revision the binary was built from, for the stamp ("" if unknown)
}

// Service runs the scaffolding use case.
type Service struct {
	kits   KitSource
	target Target
	vcs    VCS
}

// NewService wires the use case to its ports.
func NewService(k KitSource, t Target, v VCS) *Service { return &Service{kits: k, target: t, vcs: v} }

// Usage is the help text: scaffold.sh --help and aps new's option reference.
const Usage = `Scaffold a project from the agentic-project-standard kit. Never overwrites an existing file:
anything already present is listed as SKIPPED so you can merge it by hand.

  scaffold.sh                              interactive: asks for the essentials
  scaffold.sh [options] <dir>
    --lang      python | typescript | go | rust | ruby | none (default: python; ruby means Rails)
    --iac       opentofu: an infrastructure repo instead of an app (OpenTofu on AWS: live/<env> roots,
                modules/, bootstrap/, policy/). Not combinable with --lang, --framework, --deploy or
                --addons; CI is github or none. No Dockerfile, runtime contract or DDD docs.
    --framework none | django | flask (python) | encore | react (typescript) | rails (ruby): a runnable app
                django brings the postgres and celery add-ons, Valkey (Redis-compatible) and gunicorn;
                encore is Encore v2, self-hosted (never Encore Cloud), with Express and Postgres;
                react is a frontend: a single-page app (Vite) with the same module layout and
                architecture tests, its components as the driving adapter, served by nginx;
                rails is a Rails API on Postgres (Ruby is supported through Rails)
    --addons    comma list: celery, ai (python only), postgres (any); django = --framework django
    --no-ai     django without the ai add-on (pgvector, embeddings, LangGraph, a sample knowledge module)
    --profile   prototype | service | product                 (default: service)
    --ci        github | gitlab | buildkite | none            (default: github)
    --deploy    none | k8s: Kustomize manifests + a local k3d cluster  (default: none)
    --ddd / --no-ddd   strategic DDD docs: glossary, context map, canvas (default: on for product)
    --agents    comma list of agents to write hook config for: claude, codex, cursor, copilot,
                gemini, or "all"                              (default: all)
    --name      project name                                  (default: dir name)
    --module    Go module path                                (default: example.com/<name>)
  House preferences (defaults shown; change them to fit your team):
    --ai-attribution none | allowed                           (default: none)
    --python <version>                                        (default: 3.14)
    --line-length <n>                                         (default: python 120, ts/rust 110)
  Output:
    --json      print a machine-readable result on stdout (for agents and scripts)
    --dry-run   show what would be copied or skipped; write nothing
    --interactive  ask on stdin even when not a terminal (for scripted answers)
    --restore   also write the kit's files this project deleted. A re-run leaves them out: the stamp
                (.agentic-standard.json) lists every file the kit wrote, and for a project stamped
                before that list existed, git history says what was deleted since
  Every language stack gets a Dockerfile and the runtime contract (docs/runbooks/runtime.md).
  scaffold.sh <dir> <python|common> [name]                    legacy form (common = --lang none)
`

// Scaffold runs one scaffold and returns the process exit code: 0, or 1 for a rejected choice or a
// failure (reported as "error: ..." on stderr, as scaffold.sh does).
func (s *Service) Scaffold(ctx context.Context, r Request) int {
	if err := s.scaffold(ctx, r); err != nil {
		_, _ = fmt.Fprintf(r.Stderr, "error: %v\n", err) // nowhere left to report a failed write
		return 1
	}
	return 0
}

func (s *Service) scaffold(ctx context.Context, r Request) error {
	o, err := domain.ParseArgs(r.Args)
	if err != nil {
		return err
	}
	k, err := s.kits.Load(r.KitDir)
	if err != nil {
		return fmt.Errorf("loading the kit: %w", err)
	}
	if o.ShowVersion {
		_, err := fmt.Fprintln(r.Stdout, k.Version)
		return wrapWrite(err)
	}
	if o.ShowHelp {
		_, err := io.WriteString(r.Stdout, Usage)
		return wrapWrite(err)
	}
	if o.Target == "" || o.Interactive {
		if !o.Interactive && !r.StdinTerminal {
			return errors.New("no target dir given and no terminal to ask on (see --help)")
		}
		if err := s.prompt(k, &o, r); err != nil {
			return err
		}
	}
	local := func(p string) string { // a path as the process sees it, honoring WorkDir
		if r.WorkDir != "" && !filepath.IsAbs(p) {
			return filepath.Join(r.WorkDir, p)
		}
		return p
	}
	a, err := domain.Resolve(k, o, func(t string) (string, string) {
		exists := s.target.IsDir(local(t))
		abs, err := s.target.Abs(local(t))
		if err != nil {
			abs = t
		}
		base := path.Base(strings.TrimRight(filepath.ToSlash(t), "/"))
		if exists {
			base = filepath.Base(abs)
		}
		if o.DryRun && !exists {
			return t, base // a dry run creates nothing: the target stays as given
		}
		return abs, base
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotPorted) {
			return fmt.Errorf("the aps engine can't scaffold this yet: %w", err)
		}
		return err
	}
	dir := local(a.Target)
	if !a.DryRun {
		if err := s.target.MkdirAll(dir); err != nil {
			return err
		}
	}
	prior := s.priorFiles(ctx, dir)
	var deleted domain.Deleted
	if !a.Restore && prior.known != nil {
		deleted = func(rel string) bool { return prior.known[rel] }
	}
	plan, err := k.Plan(a, func(rel string) bool { return s.target.Exists(filepath.Join(dir, filepath.FromSlash(rel))) }, deleted)
	if err != nil {
		if errors.Is(err, domain.ErrNotPorted) {
			return fmt.Errorf("the aps engine can't scaffold this yet: %w", err)
		}
		return err
	}
	rep := Report{Plan: plan, KitVersion: k.Version}
	if !a.DryRun {
		if err := s.write(ctx, k, plan, dir, r.Revision, r.KitDir == "", prior, &rep); err != nil {
			return err
		}
	}
	rep.Copied = plan.Copied()
	if rep.Stamped {
		rep.Copied = append(rep.Copied, StampPath)
	}
	if rep.Next, err = nextSteps(k, plan); err != nil {
		return err
	}
	if a.JSON {
		for _, w := range rep.Warnings { // the text report shows them; with --json, stderr does too
			_, _ = fmt.Fprintf(r.Stderr, "warning: %s\n", w)
		}
	}
	if a.JSON {
		return wrapWrite(rep.WriteJSON(r.Stdout))
	}
	return wrapWrite(rep.WriteText(r.Stdout))
}

func wrapWrite(err error) error {
	if err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return nil
}

// write renders and writes every planned file, the empty directories, the stamp, and initializes git.
// prior is what an earlier scaffold of this project left: its stamp, and the paths the kit wrote there.
type prior struct {
	stamp    []byte          // nil: no stamp (never scaffolded, or the stamp was removed)
	files    []string        // the stamp's "files" (schema 3)
	hasFiles bool            // the stamp has "files"
	known    map[string]bool // paths a missing file at means the project deleted it (nil: none known)
}

// priorFiles reads what an earlier scaffold left. A schema 3 stamp lists every path the kit wrote; an
// older stamp doesn't, so for it git history says what the project deleted after it was stamped. Without
// a stamp nothing is known: the directory was never scaffolded, and every missing file is written.
func (s *Service) priorFiles(ctx context.Context, dir string) prior {
	data, err := s.target.ReadFile(filepath.Join(dir, StampPath))
	if err != nil {
		return prior{}
	}
	p := prior{stamp: data}
	if p.files, p.hasFiles = StampFiles(data); p.hasFiles {
		p.known = make(map[string]bool, len(p.files))
		for _, f := range p.files {
			p.known[f] = true
		}
		return p
	}
	p.known = s.vcs.DeletedSince(ctx, dir, StampPath)
	return p
}

// stampFiles is the stamp's new "files": the earlier ones and every path this plan has, once.
func stampFiles(p prior, plan *domain.Plan) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range append(append([]string(nil), p.files...), plan.Paths()...) {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

func (s *Service) write(ctx context.Context, k *domain.Kit, plan *domain.Plan, dir, revision string, embedded bool, p prior, rep *Report) error {
	for _, e := range plan.Entries {
		data := e.Content
		if !e.Generated {
			src, err := fs.ReadFile(k.FS, e.Src)
			if err != nil {
				return fmt.Errorf("reading the kit's %s: %w", e.Src, err)
			}
			if data, err = plan.Render(e.Dest, src); err != nil {
				return err
			}
		}
		if err := s.target.WriteNew(filepath.Join(dir, filepath.FromSlash(e.Dest)), data, e.Mode); err != nil {
			return err
		}
	}
	for _, d := range plan.Dirs {
		if err := s.target.MkdirAll(filepath.Join(dir, filepath.FromSlash(d))); err != nil {
			return err
		}
	}
	stamp := filepath.Join(dir, StampPath)
	files := stampFiles(p, plan)
	switch {
	case !s.target.Exists(stamp):
		if err := s.target.WriteNew(stamp, Stamp(plan.Answers, k.Version, embedded, revision, files), 0o644); err != nil {
			return err
		}
		rep.Stamped = true
	case p.stamp != nil:
		// The rest of the stamp stays as it is: it says what the project was scaffolded from.
		updated, err := WithStampFiles(p.stamp, files)
		if err != nil {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("the files written weren't recorded in %s (%v), so a later re-run may write them again if you delete them", StampPath, err))
			break
		}
		if !bytes.Equal(updated, p.stamp) {
			if err := s.target.Replace(stamp, updated, 0o644); err != nil {
				return err
			}
		}
	}
	// Only initialize a repository when the target isn't already inside one. A worktree's .git is a file,
	// and a subdirectory of a repository has none: git init there would re-initialize the shared repository
	// or nest a second one.
	if top, ok := s.vcs.TopLevel(ctx, dir); ok {
		rep.Git = fmt.Sprintf("already inside a git work tree (%s): git init skipped", top)
		return nil
	}
	if err := s.vcs.Init(ctx, dir); err != nil {
		return err
	}
	rep.Git = "initialized a git repository on main"
	return nil
}

// prompt asks kit.toml's questions on stdin, as scaffold.sh's interactive mode does.
func (s *Service) prompt(k *domain.Kit, o *domain.Options, r Request) error {
	if _, err := fmt.Fprintf(r.Stdout, "agentic-project-standard %s: new project\n", k.Version); err != nil {
		return wrapWrite(err)
	}
	in := bufio.NewReader(r.Stdin)
	fields := map[string]*string{
		"target": &o.Target, "lang": &o.Lang, "iac": &o.IAC, "framework": &o.Framework, "addons": &o.Addons,
		"profile": &o.Profile, "ci": &o.CI, "deploy": &o.Deploy, "name": &o.Name, "module": &o.Module,
	}
	for _, p := range k.Manifest.Prompts {
		v := domain.Vars{Str: map[string]string{}, List: map[string][]string{}}
		for _, n := range domain.StringVars {
			v.Str[n] = ""
		}
		for n, f := range fields {
			v.Str[n] = *f
		}
		v.Str["target_base"] = path.Base(o.Target)
		ok, err := p.When.Eval(v)
		if err != nil {
			return fmt.Errorf("prompt %s: %w", p.Var, err)
		}
		if !ok {
			continue
		}
		def, err := domain.Interpolate(p.Default, v, nil)
		if err != nil {
			return fmt.Errorf("prompt %s: %w", p.Var, err)
		}
		hint := ""
		if len(p.Choices) > 0 {
			hint = " [" + strings.Join(p.Choices, "/") + "]"
		}
		for {
			if r.StdinTerminal {
				_, _ = fmt.Fprintf(r.Stderr, "%s%s (default: %s): ", p.Text, hint, def) // best effort, as read -p
			}
			line, err := in.ReadString('\n')
			if err != nil { // read fails at end of input, even after a partial line
				return errors.New("no input")
			}
			answer := strings.Trim(line, " \t\n")
			if answer == "" {
				answer = def
			}
			if len(p.Choices) == 0 || contains(p.Choices, answer) {
				if p.NoneIsEmpty && answer == "none" {
					answer = ""
				}
				if to, ok := p.Redirect[answer]; ok {
					*fields[to], answer = answer, ""
				}
				*fields[p.Var] = answer
				break
			}
			if _, err := fmt.Fprintf(r.Stdout, "  choose one of: %s\n", strings.Join(p.Choices, " ")); err != nil {
				return wrapWrite(err)
			}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func nextSteps(k *domain.Kit, plan *domain.Plan) ([]string, error) {
	var out []string
	for _, n := range k.Manifest.Next {
		ok, err := n.When.Eval(plan.Vars)
		if err != nil {
			return nil, fmt.Errorf("next step: %w", err)
		}
		if !ok {
			continue
		}
		text, err := domain.Interpolate(n.Text, plan.Vars, nil)
		if err != nil {
			return nil, fmt.Errorf("next step: %w", err)
		}
		out = append(out, text)
	}
	return out, nil
}
