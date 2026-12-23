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
}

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
	if s.Schema != 2 || s.Answers["name"] != "svc" || s.Template["source"] != "embedded" || s.Template["revision"] != "abc123" ||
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
	for _, args := range []string{"--lang go --module example.org/x/y", "--framework rails", "--framework encore --deploy k8s", "--lang rust --line-length 99", "--iac opentofu"} {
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
	s := string(application.Stamp(a, "1.0.0", false, "rev"))
	want := "{\n  \"standard\": \"agentic-project-standard\",\n  \"version\": \"1.0.0\",\n  \"lang\": \"python\",\n  \"framework\": \"none\",\n  \"iac\": \"none\",\n  \"addons\": [],\n  \"profile\": \"service\",\n  \"ci\": \"github\",\n  \"deploy\": \"none\",\n  \"ddd\": false,\n  \"agents\": [\"claude\"],\n  \"schema\": 2,\n"
	if !strings.HasPrefix(s, want) || !strings.Contains(s, `"source": "directory", "revision": ""`) {
		t.Errorf("stamp:\n%s", s)
	}
}
