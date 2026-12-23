package doctor_test

// Parity: the Go doctor (with the kit embedded in the test binary) and doctor.sh (from this checkout) must
// print the same report, text and --json, byte for byte, and exit with the same code, on clean scaffolds
// of every stack, on scaffolds with each check's mistake planted, on repositories that were never
// scaffolded, and on usage errors. Doctor is read-only, so both audit the same directory. Run with
// APS_PARITY=1 (needs bash and git); selftest/run.sh cli does.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor"
)

func kitDir(t *testing.T) string {
	t.Helper()
	if os.Getenv("APS_PARITY") != "1" {
		t.Skip("set APS_PARITY=1 to compare doctor with doctor.sh (needs bash and git)")
	}
	d, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "skills", "agentic-project-standard"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

type result struct {
	code           int
	stdout, stderr string
}

func sh(t *testing.T, dir string, name string, args ...string) result {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), name, args...) // #nosec G204 -- test fixtures
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError) //nolint:errorlint // exec returns the concrete type
		if !ok {
			t.Fatalf("%s %v: %v", name, args, err)
		}
		code = ee.ExitCode()
	}
	return result{code, out.String(), errb.String()}
}

func compare(t *testing.T, kit, cwd, name string, args ...string) {
	t.Helper()
	want := sh(t, cwd, "bash", append([]string{filepath.Join(kit, "doctor.sh")}, args...)...)
	var out, errb bytes.Buffer
	code := doctor.New(doctor.Config{Stdout: &out, Stderr: &errb}).Run(context.Background(), "", cwd, args)
	got := result{code, out.String(), errb.String()}
	if want != got {
		t.Errorf("%s (doctor %s): differs\n--- doctor.sh: exit %d\n%s%s--- Go: exit %d\n%s%s", name, strings.Join(args, " "),
			want.code, want.stdout, want.stderr, got.code, got.stdout, got.stderr)
	}
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- a test's temp tree
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil { // #nosec G703 -- a test's temp tree
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	name     string
	scaffold string // scaffold.sh options ("" = an empty directory)
	commit   bool   // commit everything after setup
	setup    func(t *testing.T, d string)
}

func TestDoctorParity(t *testing.T) {
	kit := kitDir(t)
	base := t.TempDir()
	filled := func(t *testing.T, d string) {
		t.Helper()
		data, _ := os.ReadFile(filepath.Join(d, "AGENTS.md")) // #nosec G304 -- a test's temp tree
		var keep []string
		for _, l := range strings.Split(string(data), "\n") {
			if !strings.Contains(l, "<") {
				keep = append(keep, l)
			}
		}
		write(t, filepath.Join(d, "AGENTS.md"), strings.Join(keep, "\n"), 0o644)
	}
	rm := func(paths ...string) func(*testing.T, string) {
		return func(t *testing.T, d string) {
			t.Helper()
			for _, p := range paths {
				if err := os.RemoveAll(filepath.Join(d, p)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	fixtures := []fixture{
		// clean scaffolds of every stack (the template's AGENTS.md placeholders are its one failure)
		{name: "python", scaffold: "--lang python"},
		{name: "django k8s product", scaffold: "--framework django --deploy k8s --profile product", commit: true},
		{name: "flask postgres gitlab", scaffold: "--framework flask --addons postgres --ci gitlab"},
		{name: "typescript buildkite", scaffold: "--lang typescript --ci buildkite", commit: true},
		{name: "encore k8s", scaffold: "--framework encore --deploy k8s"},
		{name: "go", scaffold: "--lang go --profile product", commit: true},
		{name: "rust", scaffold: "--lang rust"},
		{name: "rails k8s", scaffold: "--framework rails --deploy k8s"},
		{name: "none, no CI", scaffold: "--lang none --ci none", commit: true},
		{name: "prototype", scaffold: "--lang python --profile prototype"},
		{name: "iac", scaffold: "--iac opentofu", commit: true},
		{name: "iac, no CI", scaffold: "--iac opentofu --ci none --profile prototype"},
		// each check's mistake planted in a scaffold
		{name: "filled in, all locks committed", scaffold: "--lang python", commit: true, setup: func(t *testing.T, d string) {
			filled(t, d)
			write(t, filepath.Join(d, "uv.lock"), "version = 1\n", 0o644)
			write(t, filepath.Join(d, ".tools/bin/gitleaks"), "#!/bin/sh\n", 0o755)
			write(t, filepath.Join(d, ".git/hooks/pre-commit"), "#!/bin/sh\n# lefthook\n", 0o755)
		}},
		{name: "long AGENTS.md, CLAUDE.md without import", scaffold: "--lang go", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, "AGENTS.md"), strings.Repeat("a fact\n", 151), 0o644)
			write(t, filepath.Join(d, "CLAUDE.md"), "notes\n", 0o644)
		}},
		{name: "gate not executable, security scripts missing", scaffold: "--lang rust", setup: func(t *testing.T, d string) {
			if err := os.Chmod(filepath.Join(d, "scripts/check.sh"), 0o644); err != nil { // #nosec G302 -- the planted mistake
				t.Fatal(err)
			}
			rm("scripts/security.sh")(t, d)
		}},
		{name: "no gate, no settings, no hooks", scaffold: "--lang none", setup: rm("scripts/check.sh", ".claude/settings.json", ".claude/hooks")},
		{name: "settings without guards or denies; stale and non-executable hooks", scaffold: "--lang typescript", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, ".claude/settings.json"), "{}\n", 0o644)
			write(t, filepath.Join(d, ".claude/hooks/_lib.sh"), "# changed\n", 0o755)
			write(t, filepath.Join(d, ".claude/hooks/zz.sh"), "x\n", 0o644)
			write(t, filepath.Join(d, ".claude/hooks/sub/aa.sh"), "x\n", 0o644)
			write(t, filepath.Join(d, ".claude/hooks/_lib2.sh"), "x\n", 0o600)
		}},
		{name: "no architecture tests, lockfile not committed", scaffold: "--lang python", commit: true, setup: func(t *testing.T, d string) {
			rm("tests/architecture")(t, d)
			write(t, filepath.Join(d, "uv.lock"), "x\n", 0o644)
		}},
		{name: "yarn and pnpm locks", scaffold: "--lang typescript", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, "pnpm-lock.yaml"), "x\n", 0o644)
			write(t, filepath.Join(d, "yarn.lock"), "x\n", 0o644)
		}},
		{name: "poetry lock, no git", scaffold: "--lang python", setup: func(t *testing.T, d string) {
			rm(".git")(t, d)
			write(t, filepath.Join(d, "poetry.lock"), "x\n", 0o644)
		}},
		{name: "unpinned actions, :latest images, unpinned bases, root user", scaffold: "--lang go --ci gitlab", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, ".github/workflows/b.yml"), "steps:\n  - uses: actions/checkout@v4\n  - uses: ./local\n  - uses: org/x@0123456789012345678901234567890123456789\n", 0o644)
			write(t, filepath.Join(d, ".github/workflows/a.yaml"), "  - uses: actions/checkout@v4 # dup\n  - uses:   zz/y@main\n", 0o644)
			write(t, filepath.Join(d, ".github/workflows/sub/c.txt"), "uses: aa/b@v1\n", 0o644)
			write(t, filepath.Join(d, "Dockerfile"), "# FROM a:latest\nFROM golang:1.27 as build\nFROM build AS second\nFROM build\nFROM scratch\nFROM alpine:3 AS x\nFROM x\nUSER root\n", 0o644)
			write(t, filepath.Join(d, "compose.yml"), "services:\n  db:\n    image: postgres\n", 0o644)
			write(t, filepath.Join(d, ".buildkite/z.yml"), "image: q:latest\n", 0o644)
			write(t, filepath.Join(d, ".buildkite/a/p.yml"), "  image: r:latest\n", 0o644)
		}},
		{name: "encore without Dockerfile, k8s without default-deny, no update bot", scaffold: "--lang typescript --deploy k8s --ci gitlab", setup: func(t *testing.T, d string) {
			rm("Dockerfile", "deploy/k8s/base/networkpolicy.yaml", "renovate.json")(t, d)
			write(t, filepath.Join(d, "encore.app.json"), "{}\n", 0o644)
		}},
		{name: "no Dockerfile", scaffold: "--lang rust", setup: rm("Dockerfile")},
		{name: "CI that skips the gate; .gitignore without .env; committed secrets", scaffold: "--lang python", commit: true, setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, ".github/workflows/pr-checks.yml"), "jobs: {}\n", 0o644)
			write(t, filepath.Join(d, ".gitignore"), "build/\n", 0o644)
			for _, f := range []string{".env", "a/.env.prod", "key.pem", "ssh/id_rsa", ".env.example", "b.env", "c/.env.sample"} {
				write(t, filepath.Join(d, f), "x\n", 0o644)
			}
			sh(t, d, "git", "add", "-f", ".")
		}},
		{name: "no CI at all", scaffold: "--lang go", setup: rm(".github")},
		{name: "behind the standard", scaffold: "--lang go", setup: func(t *testing.T, d string) {
			data, _ := os.ReadFile(filepath.Join(d, ".agentic-standard.json")) // #nosec G304 -- a test's temp tree
			s := strings.Replace(string(data), `"version": "`, `"version": "0.0.1-`, 1)
			s = strings.Replace(s, `  "profile": "service",`+"\n", "", 1)
			write(t, filepath.Join(d, ".agentic-standard.json"), s, 0o644)
		}},
		{name: "a schema 2 stamp (written by the engine)", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, ".agentic-standard.json"), "{\n  \"standard\": \"agentic-project-standard\",\n  \"version\": \"0.13.0\",\n  \"lang\": \"go\",\n  \"framework\": \"none\",\n  \"iac\": \"none\",\n  \"addons\": [],\n  \"profile\": \"product\",\n  \"ci\": \"none\",\n  \"deploy\": \"none\",\n  \"ddd\": true,\n  \"agents\": [\"claude\"],\n  \"schema\": 2,\n  \"answers\": {\"name\": \"x\", \"module\": \"example.com/x\", \"no_ai\": false, \"ai_attribution\": \"none\", \"python\": \"3.14\", \"line_length\": \"\"},\n  \"template\": {\"kit_version\": \"0.13.0\", \"source\": \"embedded\", \"revision\": \"abc\"}\n}\n", 0o644)
		}},
		{name: "iac: lock missing and not committed, no policy", scaffold: "--iac opentofu", commit: true, setup: func(t *testing.T, d string) {
			rm("policy", "live/prod/.terraform.lock.hcl")(t, d)
			write(t, filepath.Join(d, "live/dev/.terraform.lock.hcl"), "# new\n", 0o644)
			sh(t, d, "git", "rm", "-q", "--cached", "live/dev/.terraform.lock.hcl")
			write(t, filepath.Join(d, "main.tf"), "terraform {\n  backend \"s3\" {}\n}\n", 0o644)
		}},
		{name: "iac: no roots", scaffold: "--iac opentofu", setup: rm("live", "bootstrap")},
		// never scaffolded
		{name: "empty directory"},
		{name: "an existing python repo", commit: true, setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, "pyproject.toml"), "[project]\n", 0o644)
			write(t, filepath.Join(d, ".env"), "X=1\n", 0o644)
			write(t, filepath.Join(d, ".github/workflows/ci.yml"), "jobs:\n  t:\n    steps:\n      - uses: actions/setup-python@v5\n      - run: scripts/check.sh\n", 0o644)
		}},
		{name: "an OpenTofu repo with a live lock only", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, "live/dev/.terraform.lock.hcl"), "x\n", 0o644)
			write(t, filepath.Join(d, "live/dev/main.tf"), "terraform {\n  backend \"s3\" {}\n}\n", 0o644)
		}},
		{name: "an OpenTofu repo with a root lock only", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, ".terraform.lock.hcl"), "x\n", 0o644)
		}},
		{name: "a lock file beside a package.json is an app", setup: func(t *testing.T, d string) {
			write(t, filepath.Join(d, ".terraform.lock.hcl"), "x\n", 0o644)
			write(t, filepath.Join(d, "package.json"), "{}\n", 0o644)
		}},
	}
	for i, f := range fixtures {
		d := filepath.Join(base, fmt.Sprint(i), "repo")
		if f.scaffold != "" {
			if err := os.MkdirAll(filepath.Dir(d), 0o755); err != nil { // #nosec G301 -- a test's temp tree
				t.Fatal(err)
			}
			if r := sh(t, filepath.Dir(d), "bash", append(append([]string{filepath.Join(kit, "scaffold.sh")}, strings.Fields(f.scaffold)...), "repo")...); r.code != 0 {
				t.Fatalf("%s: scaffold: %s", f.name, r.stderr)
			}
		} else {
			if err := os.MkdirAll(d, 0o755); err != nil { // #nosec G301 -- a test's temp tree
				t.Fatal(err)
			}
			if f.commit {
				sh(t, d, "git", "init", "-q", "-b", "main")
			}
		}
		if f.commit {
			sh(t, d, "git", "add", "-A")
			sh(t, d, "git", "commit", "-qm", "init", "--no-verify")
		}
		if f.setup != nil {
			f.setup(t, d)
		}
		t.Run(f.name, func(t *testing.T) {
			compare(t, kit, filepath.Dir(d), f.name, "repo")
			compare(t, kit, filepath.Dir(d), f.name, "--json", "repo")
			compare(t, kit, d, f.name, "--json") // the current directory
		})
	}
	t.Run("usage", func(t *testing.T) {
		for _, args := range [][]string{{"--bogus"}, {"missing"}, {"-h"}, {"--help", "--bogus"}, {"--bogus", "-h"}, {"missing", "."}} {
			compare(t, kit, base, "usage", args...)
		}
	})
}
