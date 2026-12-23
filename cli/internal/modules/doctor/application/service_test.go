package application_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor/domain"
)

type emptyRepo struct{}

func (emptyRepo) IsFile(string) bool         { return false }
func (emptyRepo) IsDir(string) bool          { return false }
func (emptyRepo) IsExecutable(string) bool   { return false }
func (emptyRepo) OwnerExec(string) bool      { return false }
func (emptyRepo) Read(string) ([]byte, bool) { return nil, false }
func (emptyRepo) Glob(string) []string       { return nil }
func (emptyRepo) Walk(string) []domain.Entry { return nil }
func (emptyRepo) InGit() bool                { return false }
func (emptyRepo) Tracked(string) bool        { return false }
func (emptyRepo) LsFiles() []string          { return nil }

type repos struct {
	dirs    map[string]bool
	openErr error
}

func (r repos) IsDir(d string) bool { return r.dirs[d] }
func (r repos) Open(_ context.Context, d string) (domain.Repo, string, error) {
	return emptyRepo{}, "/abs/" + d, r.openErr
}

type (
	kits struct{ err error }
	kitv struct{}
)

func (kitv) Version() string                   { return "2.0.0" }
func (kitv) Hook(string) ([]byte, bool)        { return nil, false }
func (k kits) Load(string) (domain.Kit, error) { return kitv{}, k.err }

func run(svc *application.Service, workDir string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := svc.Run(context.Background(), application.Request{WorkDir: workDir, Args: args, Stdout: &out, Stderr: &errb})
	return code, out.String(), errb.String()
}

func TestRun(t *testing.T) {
	svc := application.NewService(repos{dirs: map[string]bool{".": true, "w/r": true}}, kits{})
	code, out, _ := run(svc, "")
	if code != 1 || !strings.HasPrefix(out, "agentic-project-standard doctor (standard v2.0.0) — /abs/.\n") || !strings.Contains(out, "  FAIL  agents-md        no AGENTS.md\n        fix: ") ||
		!strings.Contains(out, "\nResult: ") {
		t.Errorf("text: %d\n%s", code, out)
	}
	code, out, _ = run(svc, "w", "--json", "r")
	if code != 1 || !strings.HasPrefix(out, `{"standard_version": "2.0.0", "project_version": "", "scaffolded": false, "lang": "none", "iac": "none", "profile": "service", "summary": {"pass": `) {
		t.Errorf("json: %d %s", code, out)
	}
	for args, want := range map[string]string{"--bogus": "doctor: unknown option --bogus\n", "nope": "doctor: no such directory: nope\n"} {
		if code, _, errOut := run(svc, "", args); code != 2 || errOut != want {
			t.Errorf("%s: %d %q", args, code, errOut)
		}
	}
	if code, out, _ := run(svc, "", "-h"); code != 0 || out != application.Help {
		t.Errorf("-h: %d", code)
	}
	if code, _, errOut := run(application.NewService(repos{dirs: map[string]bool{".": true}}, kits{err: errors.New("boom")}), ""); code != 2 || !strings.Contains(errOut, "boom") {
		t.Errorf("kit error: %d %q", code, errOut)
	}
	if code, _, errOut := run(application.NewService(repos{dirs: map[string]bool{".": true}, openErr: errors.New("bad")}, kits{}), ""); code != 2 || !strings.Contains(errOut, "bad") {
		t.Errorf("open error: %d %q", code, errOut)
	}
}

func TestJSONEscapes(t *testing.T) {
	var b bytes.Buffer
	application.WriteJSON(&b, &domain.Report{Checks: []domain.Check{{ID: "x", Status: domain.Skip, Detail: "a\"b\\c\nd\te"}}})
	if !strings.Contains(b.String(), `"detail": "a\"b\\cd\u0009e"`) || !strings.Contains(b.String(), `"skip": 1`) {
		t.Error(b.String())
	}
	b.Reset()
	application.WriteText(&b, &domain.Report{Checks: []domain.Check{{ID: "x", Status: domain.Skip, Detail: "d", Fix: "f"}}}, "/d")
	if !strings.Contains(b.String(), "  skip  x                d\n        fix: f\n") {
		t.Error(b.String())
	}
}
