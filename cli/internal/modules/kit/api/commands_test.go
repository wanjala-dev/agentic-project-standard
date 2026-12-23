package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

type fakeLocator struct {
	kit application.Kit
	ok  bool
	err error
}

func (f fakeLocator) Override(string) (application.Kit, bool, error) { return f.kit, f.ok, f.err }

// fakeEngine records what it was asked to run; it is the scaffolding engine and doctor.
type fakeEngine struct {
	code    int
	kitDir  string
	args    []string
	workDir string
}

func (f *fakeEngine) Scaffold(_ context.Context, kitDir, workDir string, args []string) int {
	f.kitDir, f.workDir, f.args = kitDir, workDir, args
	return f.code
}

func (f *fakeEngine) Run(ctx context.Context, kitDir, workDir string, args []string) int {
	return f.Scaffold(ctx, kitDir, workDir, args)
}

func newSvc(l fakeLocator, e *fakeEngine) *application.Service {
	return application.NewService(l, e, e, "9.9.9")
}

// execute runs one command under a root that defines the persistent flags, as main does.
func execute(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "aps", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().String(sharedkernel.FlagKit, "", "")
	root.PersistentFlags().StringP(sharedkernel.FlagDir, "C", "", "")
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.AddCommand(cmd)
	root.SetArgs(args)
	err := root.ExecuteContext(t.Context())
	return out.String(), err
}

func exitCode(err error) int {
	var e *sharedkernel.ExitError
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return -1
	}
	return 0
}

func TestNewPassesOnlySetFlagsInOrder(t *testing.T) {
	t.Parallel()
	e := &fakeEngine{}
	if _, err := execute(t, NewCmd(newSvc(fakeLocator{}, e)), "-C", "/w", "new", "svc", "--json", "--name", "x", "--lang", "go", "--no-ddd", "--dry-run=false"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"--lang", "go", "--no-ddd", "--name", "x", "--json", "svc"}; !reflect.DeepEqual(e.args, want) || e.workDir != "/w" {
		t.Errorf("args = %v in %q, want %v", e.args, e.workDir, want)
	}
}

func TestNewRejectsDddWithNoDdd(t *testing.T) {
	t.Parallel()
	if _, err := execute(t, NewCmd(newSvc(fakeLocator{}, &fakeEngine{})), "new", "x", "--ddd", "--no-ddd"); err == nil {
		t.Error("want an error for --ddd with --no-ddd")
	}
}

func TestBadKitWithJSONWritesAnErrorDocument(t *testing.T) {
	t.Parallel()
	svc := newSvc(fakeLocator{err: application.ErrNotFound}, &fakeEngine{})
	out, err := execute(t, NewCmd(svc), "new", "x", "--json")
	var doc map[string]string
	if exitCode(err) != sharedkernel.ExitUsage || json.Unmarshal([]byte(out), &doc) != nil || doc["error"] == "" {
		t.Errorf("new: exit %d, out %q", exitCode(err), out)
	}
	out, err = execute(t, DoctorCmd(svc), "doctor", "--json")
	if exitCode(err) != sharedkernel.ExitUsage || !strings.Contains(out, `"error"`) {
		t.Errorf("doctor: exit %d, out %q", exitCode(err), out)
	}
	if _, err := execute(t, VersionCmd(svc, "1"), "version"); exitCode(err) != sharedkernel.ExitUsage {
		t.Errorf("version: exit %d", exitCode(err))
	}
}

func TestDoctorPassesJSONAndDir(t *testing.T) {
	t.Parallel()
	e := &fakeEngine{code: 1}
	_, err := execute(t, DoctorCmd(newSvc(fakeLocator{kit: application.Kit{Dir: "/k"}, ok: true}, e)), "doctor", "--json", "repo")
	if exitCode(err) != 1 || !reflect.DeepEqual(e.args, []string{"--json", "repo"}) || e.kitDir != "/k" {
		t.Errorf("exit %d, args %v, kit %q", exitCode(err), e.args, e.kitDir)
	}
}

func TestScriptCommandsPassArgumentsVerbatim(t *testing.T) {
	t.Parallel()
	e := &fakeEngine{code: 4}
	svc := newSvc(fakeLocator{}, e)
	for _, tc := range []struct {
		cmd  *cobra.Command
		args []string
	}{
		{ScaffoldScriptCmd(svc), []string{"__scaffold", "dir", "python", "name", "--help", "--kit", "x"}},
		{DoctorScriptCmd(svc), []string{"__doctor", "--json", "-h", "--bogus"}},
	} {
		_, err := execute(t, tc.cmd, tc.args...)
		if exitCode(err) != 4 || !reflect.DeepEqual(e.args, tc.args[1:]) {
			t.Errorf("%s: exit %d, args %v", tc.args[0], exitCode(err), e.args)
		}
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	out, err := execute(t, VersionCmd(newSvc(fakeLocator{}, &fakeEngine{}), "1.0.0"), "version", "--json")
	if err != nil || out != `{"cli":"1.0.0","kit":"9.9.9","kit_source":"embedded"}`+"\n" {
		t.Errorf("embedded: %q %v", out, err)
	}
	out, _ = execute(t, VersionCmd(newSvc(fakeLocator{}, &fakeEngine{}), "1.0.0"), "version")
	if out != "aps 1.0.0\nkit 9.9.9 (embedded)\n" {
		t.Errorf("text: %q", out)
	}
	svc := newSvc(fakeLocator{kit: application.Kit{Dir: "/k", Version: "2", Source: "env"}, ok: true}, &fakeEngine{})
	out, _ = execute(t, VersionCmd(svc, "1.0.0"), "version")
	if out != "aps 1.0.0\nkit 2 (/k, found via env)\n" {
		t.Errorf("override: %q", out)
	}
}

func TestFlagCompletion(t *testing.T) {
	t.Parallel()
	out, err := execute(t, NewCmd(newSvc(fakeLocator{}, &fakeEngine{})), cobra.ShellCompRequestCmd, "new", "--lang", "")
	if err != nil || !strings.Contains(out, "python\n") || !strings.Contains(out, "rust\n") {
		t.Errorf("completion = %q, %v", out, err)
	}
}

// TestFlagsMatchTheEngine: aps new's flags are the scaffolding engine's options (scaffold.sh's command
// line), minus --version and --help, which aps answers itself.
func TestFlagsMatchTheEngine(t *testing.T) {
	t.Parallel()
	var inEngine []string
	for _, o := range scaffolding.OptionNames() {
		if o != "--version" && o != "--help" && o != "-h" {
			inEngine = append(inEngine, strings.TrimPrefix(o, "--"))
		}
	}
	var inCLI []string
	for _, f := range ScaffoldFlags() {
		inCLI = append(inCLI, f.Name)
	}
	sort.Strings(inCLI)
	if !reflect.DeepEqual(inEngine, inCLI) {
		t.Errorf("engine options %v\naps new flags  %v", inEngine, inCLI)
	}
}
