package domain

import (
	"io/fs"
	"path"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

// memRepo is an in-memory repository: files with modes, plus git state.
type memRepo struct {
	fs      fstest.MapFS
	git     bool
	tracked map[string]bool
}

func (m *memRepo) stat(rel string) (fs.FileInfo, bool) {
	st, err := fs.Stat(m.fs, rel)
	return st, err == nil
}

func (m *memRepo) IsFile(rel string) bool { st, ok := m.stat(rel); return ok && st.Mode().IsRegular() }
func (m *memRepo) IsDir(rel string) bool  { st, ok := m.stat(rel); return ok && st.IsDir() }
func (m *memRepo) IsExecutable(rel string) bool {
	st, ok := m.stat(rel)
	return ok && st.Mode().Perm()&0o111 != 0
}

func (m *memRepo) OwnerExec(rel string) bool {
	st, ok := m.stat(rel)
	return ok && st.Mode().Perm()&0o100 != 0
}

func (m *memRepo) Read(rel string) ([]byte, bool) {
	d, err := fs.ReadFile(m.fs, rel)
	return d, err == nil
}

func (m *memRepo) Glob(p string) []string {
	out, _ := fs.Glob(m.fs, p)
	return out
}

func (m *memRepo) Walk(rel string) []Entry {
	var out []Entry
	_ = fs.WalkDir(m.fs, rel, func(p string, d fs.DirEntry, _ error) error {
		if p != rel {
			out = append(out, Entry{Path: p, IsDir: d.IsDir()})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func (m *memRepo) InGit() bool             { return m.git }
func (m *memRepo) Tracked(rel string) bool { return m.tracked[rel] }
func (m *memRepo) LsFiles() []string {
	var out []string
	for f := range m.tracked {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

type memKit map[string]string

func (k memKit) Version() string { return "1.0.0" }
func (k memKit) Hook(n string) ([]byte, bool) {
	v, ok := k[n]
	return []byte(v), ok
}

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s), Mode: 0o644} }
func exe(s string) *fstest.MapFile  { return &fstest.MapFile{Data: []byte(s), Mode: 0o755} }
func check(r *Report, id string) (Check, bool) {
	for _, c := range r.Checks {
		if c.ID == id {
			return c, true
		}
	}
	return Check{}, false
}

func expect(t *testing.T, r *Report, want map[string]string) {
	t.Helper()
	for id, w := range want {
		c, ok := check(r, id)
		status, detail, _ := strings.Cut(w, " ")
		if !ok || c.Status != status || !strings.Contains(c.Detail, detail) {
			t.Errorf("%s: got %+v (present %v), want %s %q", id, c, ok, status, detail)
		}
	}
}

func goodRepo() *memRepo {
	return &memRepo{git: true, tracked: map[string]bool{"uv.lock": true}, fs: fstest.MapFS{
		".agentic-standard.json":                  file("{\n  \"version\": \"1.0.0\",\n  \"lang\": \"python\",\n  \"iac\": \"none\",\n  \"profile\": \"service\",\n  \"ci\": \"github\"\n}\n"),
		"AGENTS.md":                               file("<One paragraph\n"),
		"CLAUDE.md":                               file("@AGENTS.md\n"),
		"scripts/check.sh":                        exe("x"),
		"scripts/security.sh":                     exe("x"),
		"scripts/install-tools.sh":                exe("x"),
		".tools/bin/gitleaks":                     exe("x"),
		".git/hooks/pre-commit":                   file("lefthook"),
		".claude/settings.json":                   file(`block_push_to_main.sh block_sensitive_writes.sh "deny" Read(.env`),
		".claude/hooks/_lib.sh":                   exe("lib"),
		".claude/hooks/block_push_to_main.sh":     exe("push"),
		".claude/hooks/block_sensitive_writes.sh": exe("writes"),
		"tests/architecture/test_x.py":            file(""),
		"uv.lock":                                 file(""),
		".github/workflows/ci.yml":                file("- uses: a/b@0123456789012345678901234567890123456789\n- run: scripts/check.sh\n"),
		".github/dependabot.yml":                  file(""),
		"Dockerfile":                              file("FROM p@sha256:1 AS build\nFROM build\nUSER 65532:65532\n"),
		"deploy/k8s/base/np.yaml":                 file("name: default-deny\n"),
		".gitignore":                              file(".env\n"),
	}}
}

var kit = memKit{"_lib.sh": "lib", "block_push_to_main.sh": "push", "block_sensitive_writes.sh": "writes"}

func TestAHealthyRepoPasses(t *testing.T) {
	r := goodRepo()
	r.fs["AGENTS.md"] = file("# facts\n")
	r.fs["CLAUDE.md"] = file("@AGENTS.md\n")
	rep := Run(r, kit)
	if rep.Count(Fail) != 0 || rep.Count(Warn) != 0 || rep.Lang != "python" || !rep.Scaffolded {
		t.Errorf("%+v", rep)
	}
}

func TestEachMistakeIsCaught(t *testing.T) {
	r := goodRepo()
	r.fs[".agentic-standard.json"] = file("{\n  \"version\": \"0.9.0\",\n  \"lang\": \"python\",\n  \"ci\": \"github\"\n}\n")
	r.fs["AGENTS.md"] = file(strings.Repeat("<One paragraph\n", 151))
	r.fs["CLAUDE.md"] = file("notes\n")
	r.fs["scripts/check.sh"] = file("x")
	delete(r.fs, "scripts/security.sh")
	delete(r.fs, ".tools/bin/gitleaks")
	r.fs[".git/hooks/pre-commit"] = file("husky")
	r.fs[".claude/settings.json"] = file("{}")
	r.fs[".claude/hooks/_lib.sh"] = exe("changed")
	r.fs[".claude/hooks/x.sh"] = file("")
	delete(r.fs, "tests/architecture/test_x.py")
	r.tracked = map[string]bool{".env": true, "k.pem": true, ".env.example": true}
	r.fs[".github/workflows/ci.yml"] = file("- uses: a/b@v1\n- uses: ./x\n")
	delete(r.fs, ".github/dependabot.yml")
	r.fs["Dockerfile"] = file("# FROM x:latest\nFROM a:1\nFROM b:latest\nUSER root\n")
	r.fs["deploy/k8s/base/np.yaml"] = file("")
	r.fs[".gitignore"] = file("build\n")
	rep := Run(r, kit)
	expect(t, rep, map[string]string{ // #nosec G101 -- check ids and expected statuses, no credentials
		"version": "warn scaffolded from v0.9.0", "agents-md": "fail 151 unfilled", "agents-md-size": "warn 151 lines",
		"claude-md": "warn doesn't import", "gate": "fail not executable", "security-scripts": "fail missing",
		"tools": "warn not installed", "git-hooks": "warn not enabled", "guard-hooks": "fail doesn't run",
		"permissions": "fail no permission", "hook-files": "warn differ", "hook-exec": "fail .claude/hooks/x.sh ",
		"lockfile": "fail uv.lock exists but is not committed", "actions-pinned": "fail a/b@v1 ",
		"no-latest": "fail Dockerfile:3:FROM b:latest ", "images-pinned": "warn a:1 b:latest ",
		"image-user": "fail numeric", "netpol": "warn default-deny", "update-bot": "warn no dependency",
		"ci": "fail doesn't run", "gitignore": "fail doesn't cover", "tracked-secrets": "fail .env k.pem ",
		"arch-tests": "fail no architecture tests (tests/architecture)",
	})
	if rep.Profile != "" {
		t.Errorf("a stamp without a profile reports an empty profile, as doctor.sh: %q", rep.Profile)
	}
}

func TestDetection(t *testing.T) {
	cases := []struct {
		files map[string]*fstest.MapFile
		lang  string
		iac   string
		want  map[string]string
	}{
		{map[string]*fstest.MapFile{}, "none", "", map[string]string{"stamp": "warn detected: none", "arch-tests": "warn no language stack", "ci": "fail no CI pipeline", "agents-md": "fail no AGENTS.md", "guard-hooks": "fail no .claude", "hook-files": "fail missing", "gate": "fail no scripts/check.sh"}},
		{map[string]*fstest.MapFile{"package.json": file(""), "yarn.lock": file(""), "pnpm-lock.yaml": file("")}, "typescript", "", map[string]string{"lockfile": "pass yarn.lock", "container": "warn no Dockerfile"}},
		{map[string]*fstest.MapFile{"go.mod": file(""), "encore.app.json": file("")}, "go", "", map[string]string{"container": "pass Encore"}},
		{map[string]*fstest.MapFile{"Cargo.toml": file("")}, "rust", "", map[string]string{"lockfile": "fail no lockfile (Cargo.lock)"}},
		{map[string]*fstest.MapFile{"Gemfile": file(""), "Gemfile.lock": file("")}, "ruby", "", map[string]string{"lockfile": "pass Gemfile.lock"}},
		{map[string]*fstest.MapFile{"pyproject.toml": file(""), "poetry.lock": file("")}, "python", "", map[string]string{"lockfile": "pass poetry.lock"}},
		{
			map[string]*fstest.MapFile{"live/dev/.terraform.lock.hcl": file(""), "live/dev/main.tf": file(`backend "s3" {}`), "bootstrap/main.tf": file(`backend "s3"`), "policy/a.rego": file("")},
			"none", "opentofu",
			map[string]string{"stamp": "warn detected: iac/opentofu", "arch-tests": "pass policy", "lockfile": "fail bootstrap/.terraform.lock.hcl (missing)"},
		},
		{map[string]*fstest.MapFile{".terraform.lock.hcl": file("")}, "none", "opentofu", map[string]string{"lockfile": "warn no OpenTofu roots", "arch-tests": "fail no policy"}},
		{map[string]*fstest.MapFile{".terraform.lock.hcl": file(""), "main.tf": file(`backend "x"`)}, "none", "opentofu", map[string]string{"lockfile": "pass every root"}},
		{map[string]*fstest.MapFile{".agentic-standard.json": file(`"lang": "none", "ci": "none", "profile": "prototype", "iac": "opentofu",`)}, "none", "opentofu", map[string]string{"arch-tests": "skip prototype", "ci": "warn --ci none"}},
	}
	for i, c := range cases {
		r := &memRepo{fs: fstest.MapFS(c.files), tracked: map[string]bool{}}
		rep := Run(r, kit)
		if rep.Lang != c.lang || rep.IAC != c.iac {
			t.Errorf("case %d: lang %q iac %q", i, rep.Lang, rep.IAC)
		}
		expect(t, rep, c.want)
	}
}

func TestStampValue(t *testing.T) {
	s := []byte("{\n  \"version\": \"1.2.3\",\n  \"template\": {\"kit_version\": \"9\"}\n  \"addons\": [\"a\"],\n}")
	if StampValue(s, "version") != "1.2.3" || StampValue(s, "kit_version") != "9" || StampValue(s, "nope") != "" {
		t.Error("StampValue")
	}
	if join(".", "x") != "x" || join("a", "x") != "a/x" || path.Base("a/b") != "b" {
		t.Error("join")
	}
}
