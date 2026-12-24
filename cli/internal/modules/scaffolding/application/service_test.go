package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/domain"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/infrastructure"
)

// fakeGit records calls instead of running git.
type fakeGit struct {
	top     string
	inits   []string
	initErr error
	deleted map[string]bool // what DeletedSince reports
}

func (g *fakeGit) DeletedSince(_ context.Context, _, _ string) map[string]bool { return g.deleted }

func (g *fakeGit) TopLevel(_ context.Context, _ string) (string, bool) { return g.top, g.top != "" }
func (g *fakeGit) Init(_ context.Context, dir string) error {
	g.inits = append(g.inits, dir)
	return g.initErr
}

type result struct {
	code           int
	stdout, stderr string
}

func scaffold(t *testing.T, g *fakeGit, dir, stdin string, terminal bool, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	svc := application.NewService(infrastructure.Kits{}, infrastructure.Disk{}, g)
	code := svc.Scaffold(context.Background(), application.Request{
		WorkDir: dir, Args: args, Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb,
		StdinTerminal: terminal, Revision: "abc123",
	})
	return result{code, out.String(), errb.String()}
}

func TestScaffoldWritesAProject(t *testing.T) {
	dir := t.TempDir()
	g := &fakeGit{}
	r := scaffold(t, g, dir, "", false, "--framework", "django", "--deploy", "k8s", "--profile", "prototype", "svc")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	p := filepath.Join(dir, "svc")
	for _, f := range []string{"manage.py", "deploy/k8s/components/celery/celery.yaml", ".claude/rules/django.md", "docs/plans"} {
		if _, err := os.Stat(filepath.Join(p, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	if _, err := os.Stat(filepath.Join(p, "tests/architecture")); err == nil {
		t.Error("prototype: architecture tests copied")
	}
	settings, _ := os.ReadFile(filepath.Join(p, ".claude/settings.json")) // #nosec G304 -- the test's own project
	if strings.Contains(string(settings), `"Stop"`) {
		t.Error("prototype: Stop hook kept")
	}
	if st, _ := os.Stat(filepath.Join(p, "manage.py")); st.Mode().Perm()&0o100 == 0 {
		t.Error("manage.py is not executable")
	}
	stamp, _ := os.ReadFile(filepath.Join(p, application.StampPath)) // #nosec G304 -- the test's own project
	var s struct {
		Version  string
		Addons   []string
		Schema   int
		Answers  map[string]any
		Template map[string]string
	}
	if err := json.Unmarshal(stamp, &s); err != nil {
		t.Fatalf("stamp: %v\n%s", err, stamp)
	}
	if s.Schema != 3 || s.Answers["name"] != "svc" || s.Template["source"] != "embedded" || s.Template["revision"] != "abc123" ||
		strings.Join(s.Addons, ",") != "django,postgres,celery,ai" {
		t.Errorf("stamp: %+v", s)
	}
	for _, want := range []string{"Scaffolded 'svc' (python/django + postgres, celery, ai, prototype, ci: github, deploy: k8s)", "added for django: postgres celery ai", "git:     initialized a git repository on main"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("report lacks %q:\n%s", want, r.stdout)
		}
	}
	if len(g.inits) != 1 {
		t.Errorf("git init calls: %v", g.inits)
	}

	// Again: everything is skipped, nothing changes, git init is skipped inside the work tree.
	g.top = p
	r = scaffold(t, g, dir, "", false, "--framework", "django", "--deploy", "k8s", "--profile", "prototype", "svc")
	if r.code != 0 || !strings.Contains(r.stdout, "copied:  0 files") || !strings.Contains(r.stdout, "SKIPPED") ||
		!strings.Contains(r.stdout, "git init skipped") || len(g.inits) != 1 {
		t.Errorf("re-scaffold: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

func TestScaffoldJSONDryRun(t *testing.T) {
	dir := t.TempDir()
	r := scaffold(t, &fakeGit{}, dir, "", false, "--lang", "none", "--ci", "gitlab", "--json", "--dry-run", "x")
	var rep struct {
		Target  string
		DryRun  bool `json:"dry_run"`
		Copied  []string
		Skipped []string
		Next    []string
	}
	if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil || r.code != 0 {
		t.Fatalf("%d %v\n%s%s", r.code, err, r.stdout, r.stderr)
	}
	if rep.Target != "x" || !rep.DryRun || len(rep.Copied) < 20 || rep.Skipped == nil || !strings.Contains(strings.Join(rep.Copied, " "), "renovate.json") {
		t.Errorf("%+v", rep)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a dry run created the target")
	}
}

func TestScaffoldPromptsOnATerminal(t *testing.T) {
	dir := t.TempDir()
	r := scaffold(t, &fakeGit{}, dir, "p\ncobol\nnone\n\nservice\nnone\n\n", true)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "Language, or opentofu for an infrastructure repo [python/typescript/go/rust/ruby/none/opentofu] (default: python): ") ||
		!strings.Contains(r.stderr, "Project name (default: p): ") || !strings.Contains(r.stdout, "choose one of: python typescript go rust ruby none opentofu") {
		t.Errorf("prompts:\n%s\n%s", r.stderr, r.stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "p", "scripts", "check.sh")); err != nil {
		t.Error("interactive scaffold wrote nothing")
	}
}

func TestScaffoldErrors(t *testing.T) {
	dir := t.TempDir()
	for args, want := range map[string]string{
		"--bogus": "error: unknown option --bogus\n",
		"":        "error: no target dir given and no terminal to ask on (see --help)\n",
	} {
		r := scaffold(t, &fakeGit{}, dir, "", false, strings.Fields(args)...)
		if r.code != 1 || r.stderr != want {
			t.Errorf("%q: exit %d, stderr %q; want %q", args, r.code, r.stderr, want)
		}
	}
	if r := scaffold(t, &fakeGit{}, dir, "", false, "--version"); r.code != 0 || strings.TrimSpace(r.stdout) == "" {
		t.Errorf("--version: %+v", r)
	}
	if r := scaffold(t, &fakeGit{}, dir, "", false, "--help"); r.code != 0 || !strings.Contains(r.stdout, "Never overwrites") {
		t.Errorf("--help: %+v", r)
	}
	if r := scaffold(t, &fakeGit{initErr: errors.New("boom")}, dir, "", false, "--lang", "none", "y"); r.code != 1 || !strings.Contains(r.stderr, "boom") {
		t.Errorf("git init failure: %+v", r)
	}
	if r := scaffold(t, &fakeGit{}, dir, "q\n", false, "--interactive"); r.code != 1 || r.stderr != "error: no input\n" {
		t.Errorf("end of input: %+v", r)
	}
	if err := os.WriteFile(filepath.Join(dir, "afile"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := scaffold(t, &fakeGit{}, dir, "", false, "--lang", "none", "afile/sub"); r.code != 1 {
		t.Errorf("target under a file: %+v", r)
	}
}

// partialKit is the embedded kit with some layer manifests removed, as a kit mid-port would be.
type partialKit struct{ drop []string }

func (p partialKit) Load(dir string) (*domain.Kit, error) {
	k, err := infrastructure.Kits{}.Load(dir)
	if err != nil {
		return nil, err
	}
	for _, l := range p.drop {
		delete(k.Layers, l)
	}
	return k, nil
}

func TestScaffoldNotPorted(t *testing.T) {
	dir := t.TempDir()
	for args, want := range map[string]string{
		"--lang go x":         "error: the aps engine can't scaffold this yet: layer stacks/go: not described by a manifest yet\n",
		"--framework rails x": "error: the aps engine can't scaffold this yet: --framework rails: not described by a manifest yet\n",
	} {
		var out, errb bytes.Buffer
		svc := application.NewService(partialKit{drop: []string{"stacks/go", "stacks/ruby/frameworks/rails"}}, infrastructure.Disk{}, &fakeGit{})
		code := svc.Scaffold(context.Background(), application.Request{WorkDir: dir, Args: strings.Fields(args), Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb})
		if code != 1 || errb.String() != want {
			t.Errorf("%q: exit %d, stderr %q; want %q", args, code, errb.String(), want)
		}
	}
}

func TestScaffoldEveryStack(t *testing.T) {
	dir := t.TempDir()
	for _, args := range []string{"--lang go --module example.org/x/y", "--framework rails", "--framework encore --deploy k8s", "--framework react --deploy k8s", "--lang rust --line-length 99", "--iac opentofu"} {
		r := scaffold(t, &fakeGit{}, dir, "", false, append(strings.Fields(args), "--json", "--dry-run", "p")...)
		if r.code != 0 || !strings.Contains(r.stdout, `"dry_run": true`) {
			t.Errorf("%s: exit %d %s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	r := scaffold(t, &fakeGit{}, dir, "", false, "--framework", "rails", "--name", "9-lives.api", "r")
	app, _ := os.ReadFile(filepath.Join(dir, "r", "config", "application.rb")) // #nosec G304 -- the test's own project
	gomod := scaffold(t, &fakeGit{}, dir, "", false, "--lang", "go", "--module", "example.org/x/y", "g")
	mod, _ := os.ReadFile(filepath.Join(dir, "g", "go.mod")) // #nosec G304 -- the test's own project
	if r.code != 0 || gomod.code != 0 || !strings.Contains(string(app), "App9LivesApi") || !strings.HasPrefix(string(mod), "module example.org/x/y\n") ||
		!strings.Contains(r.stdout, "(commit Gemfile.lock; Ruby 4.") {
		t.Errorf("rails %q / go.mod %q\n%s", app, mod, r.stdout)
	}
}

func TestStampKeepsSchema1First(t *testing.T) {
	a := &domain.Answers{Lang: "python", Framework: "none", IAC: "none", Addons: []string{}, Profile: "service", CI: "github", Deploy: "none", Agents: []string{"claude"}, Name: "n"}
	s := string(application.Stamp(a, "1.0.0", false, "rev", nil))
	want := "{\n  \"standard\": \"agentic-project-standard\",\n  \"version\": \"1.0.0\",\n  \"lang\": \"python\",\n  \"framework\": \"none\",\n  \"iac\": \"none\",\n  \"addons\": [],\n  \"profile\": \"service\",\n  \"ci\": \"github\",\n  \"deploy\": \"none\",\n  \"ddd\": false,\n  \"agents\": [\"claude\"],\n  \"schema\": 3,\n"
	if !strings.HasPrefix(s, want) || !strings.Contains(s, `"source": "directory", "revision": ""`) {
		t.Errorf("stamp:\n%s", s)
	}
}

func stampOf(t *testing.T, p string) ([]byte, []string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p, application.StampPath)) // #nosec G304 -- the test's own project
	if err != nil {
		t.Fatal(err)
	}
	files, _ := application.StampFiles(b)
	return b, files
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// The bug: re-running scaffold.sh on a project brought back the files it had deleted on purpose.
func TestRescaffoldLeavesOutDeletedFiles(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p")
	g := &fakeGit{}
	args := []string{"--lang", "go", "--ci", "gitlab", "p"}
	if r := scaffold(t, g, dir, "", false, args...); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	g.top = p
	_, files := stampOf(t, p)
	const gone, added = "docs/adr/0001-record-architecture-decisions.md", ".gitlab-ci.yml"
	if !has(files, gone) || !has(files, added) || !has(files, "AGENTS.md") || has(files, application.StampPath) {
		t.Fatalf("stamp files: %v", files)
	}

	// Deleted on purpose: a re-run leaves it out and says so.
	if err := os.Remove(filepath.Join(p, gone)); err != nil {
		t.Fatal(err)
	}
	r := scaffold(t, g, dir, "", false, args...)
	if _, err := os.Stat(filepath.Join(p, gone)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("re-run brought back %s", gone)
	}
	if r.code != 0 || !strings.Contains(r.stdout, "copied:  0 files") || !strings.Contains(r.stdout, "LEFT OUT (this project deleted them; --restore writes them again):\n    "+gone+"\n") {
		t.Errorf("re-run: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = scaffold(t, g, dir, "", false, append([]string{"--json", "--dry-run"}, args...)...)
	var rep struct {
		Deleted  []string
		Warnings []string
	}
	if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil || strings.Join(rep.Deleted, ",") != gone || rep.Warnings == nil || len(rep.Warnings) != 0 {
		t.Errorf("JSON: %v %+v\n%s", err, rep, r.stdout)
	}

	// A file the kit added since the last run (not in the stamp yet) is written, and recorded.
	stamp, _ := stampOf(t, p)
	edited := strings.Replace(string(stamp), "\n    \""+added+"\",", "", 1)
	if edited == string(stamp) {
		t.Fatalf("couldn't take %s out of the stamp:\n%s", added, stamp)
	}
	if err := os.WriteFile(filepath.Join(p, application.StampPath), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p, added)); err != nil {
		t.Fatal(err)
	}
	if r = scaffold(t, g, dir, "", false, args...); r.code != 0 || !strings.Contains(r.stdout, "copied:  1 files") {
		t.Errorf("new kit file: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(p, added)); err != nil {
		t.Errorf("%s (new to this project) wasn't written", added)
	}
	after, files := stampOf(t, p)
	if !has(files, added) || string(after) != string(stamp) {
		t.Errorf("stamp after the re-run isn't the original:\n%s", after)
	}

	// --restore writes the deleted file again.
	if r = scaffold(t, g, dir, "", false, append([]string{"--restore"}, args...)...); r.code != 0 || strings.Contains(r.stdout, "LEFT OUT") {
		t.Errorf("--restore: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(p, gone)); err != nil {
		t.Errorf("--restore didn't write %s", gone)
	}
}

// A project stamped before the stamp listed its files: git history says what it deleted since.
func TestRescaffoldOlderStampUsesGitHistory(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p")
	args := []string{"--lang", "none", "p"}
	if r := scaffold(t, &fakeGit{}, dir, "", false, args...); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	stamp, _ := stampOf(t, p)
	i := strings.Index(string(stamp), ",\n  \"files\": [")
	old := string(stamp[:i]) + "\n}\n" // a schema 2 stamp
	if err := os.WriteFile(filepath.Join(p, application.StampPath), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	const deleted, lost = "docs/adr/0001-record-architecture-decisions.md", "AGENTS.md"
	for _, f := range []string{deleted, lost} {
		if err := os.Remove(filepath.Join(p, f)); err != nil {
			t.Fatal(err)
		}
	}
	g := &fakeGit{top: p, deleted: map[string]bool{deleted: true}} // lost was never committed
	r := scaffold(t, g, dir, "", false, args...)
	if r.code != 0 || !strings.Contains(r.stdout, "LEFT OUT") || !strings.Contains(r.stdout, "copied:  1 files") {
		t.Errorf("older stamp: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(p, deleted)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s came back", deleted)
	}
	after, files := stampOf(t, p)
	if !strings.HasPrefix(string(after), strings.TrimSuffix(old, "\n}\n")+",\n  \"files\": [") || !has(files, deleted) || !has(files, lost) {
		t.Errorf("the stamp gained files, nothing else changed? \n%s", after)
	}
}

// A stamp aps can't edit safely is left alone, with a warning; the scaffold still succeeds.
func TestRescaffoldKeepsAStampItCantEdit(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p")
	if err := os.MkdirAll(p, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"not json", `{"files": ["x"], "version": "1"}`, "{}"} {
		if err := os.WriteFile(filepath.Join(p, application.StampPath), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		r := scaffold(t, &fakeGit{top: p}, dir, "", false, "--lang", "none", "p")
		after, _ := os.ReadFile(filepath.Join(p, application.StampPath)) // #nosec G304 -- the test's own project
		if r.code != 0 || !strings.Contains(r.stdout, "warning: the files written weren't recorded in .agentic-standard.json") || string(after) != bad {
			t.Errorf("%q: %d %q\n%s%s", bad, r.code, after, r.stdout, r.stderr)
		}
	}
}

func TestWithStampFiles(t *testing.T) {
	out, err := application.WithStampFiles([]byte("{\n  \"version\": \"1\"\n}\n"), []string{"b", "a"})
	if err != nil || string(out) != "{\n  \"version\": \"1\",\n  \"files\": [\n    \"a\",\n    \"b\"\n  ]\n}\n" {
		t.Errorf("%q %v", out, err)
	}
	again, err := application.WithStampFiles(out, []string{"c"})
	if err != nil || string(again) != "{\n  \"version\": \"1\",\n  \"files\": [\n    \"c\"\n  ]\n}\n" {
		t.Errorf("%q %v", again, err)
	}
	if empty, err := application.WithStampFiles([]byte(`{"v": 1}`), nil); err != nil || string(empty) != "{\"v\": 1,\n  \"files\": []\n}\n" {
		t.Errorf("%q %v", empty, err)
	}
}
