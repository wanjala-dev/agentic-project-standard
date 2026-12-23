package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

type fakeLocator struct {
	kit application.Kit
	err error
}

func (f fakeLocator) Locate(string) (application.Kit, error) { return f.kit, f.err }

type fakeRunner struct {
	code int
	got  sharedkernel.Invocation
}

func (f *fakeRunner) Run(_ context.Context, inv sharedkernel.Invocation) (int, error) {
	f.got = inv
	return f.code, nil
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

var testKit = application.Kit{Dir: "/kit", Version: "1.0.0", Source: "env"}

func TestNewPassesOnlySetFlagsInOrder(t *testing.T) {
	t.Parallel()
	run := &fakeRunner{code: 1}
	svc := application.NewService(fakeLocator{kit: testKit}, run)
	_, err := execute(t, NewCmd(svc), "new", "svc", "--name", "x", "--ddd", "--lang", "go", "--json=false", "-C", "/w", "--dry-run")
	if exitCode(err) != 1 {
		t.Fatalf("exit = %d (%v), want scaffold.sh's 1", exitCode(err), err)
	}
	want := []string{"--lang", "go", "--ddd", "--name", "x", "--dry-run", "svc"}
	if !reflect.DeepEqual(run.got.Args, want) || run.got.Dir != "/w" {
		t.Errorf("invocation %+v, want args %q in /w", run.got, want)
	}
}

func TestNewRejectsDddWithNoDdd(t *testing.T) {
	t.Parallel()
	svc := application.NewService(fakeLocator{kit: testKit}, &fakeRunner{})
	if _, err := execute(t, NewCmd(svc), "new", "x", "--ddd", "--no-ddd"); err == nil {
		t.Error("want an error for --ddd with --no-ddd")
	}
}

func TestKitNotFoundWithJSONWritesAnErrorDocument(t *testing.T) {
	t.Parallel()
	svc := application.NewService(fakeLocator{err: application.ErrNotFound}, &fakeRunner{})
	for _, mk := range []func(*application.Service) *cobra.Command{NewCmd, DoctorCmd} {
		cmd := mk(svc)
		out, err := execute(t, cmd, cmd.Name(), "--json")
		if exitCode(err) != sharedkernel.ExitUsage {
			t.Errorf("%s: exit %d, want 2", cmd.Name(), exitCode(err))
		}
		var doc map[string]string
		if jerr := json.Unmarshal([]byte(out), &doc); jerr != nil || !strings.Contains(doc["error"], "not found") {
			t.Errorf("%s: stdout %q is not an error document", cmd.Name(), out)
		}
		cmd = mk(svc)
		out, _ = execute(t, cmd, cmd.Name())
		if out != "" {
			t.Errorf("%s without --json: stdout %q, want nothing", cmd.Name(), out)
		}
	}
}

func TestDoctorPassesJSONAndDir(t *testing.T) {
	t.Parallel()
	run := &fakeRunner{code: 1}
	svc := application.NewService(fakeLocator{kit: testKit}, run)
	_, err := execute(t, DoctorCmd(svc), "doctor", "repo", "--json")
	if exitCode(err) != 1 || !reflect.DeepEqual(run.got.Args, []string{"--json", "repo"}) {
		t.Errorf("exit %d, args %q", exitCode(err), run.got.Args)
	}
	if _, err := execute(t, DoctorCmd(svc), "doctor", "a", "b"); err == nil {
		t.Error("two dirs: want a usage error")
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	found := application.NewService(fakeLocator{kit: testKit}, nil)
	out, err := execute(t, VersionCmd(found, "1.0.0"), "version")
	if err != nil || out != "aps 1.0.0\nkit 1.0.0 (/kit, found via env)\n" {
		t.Errorf("text = %q, %v", out, err)
	}
	out, err = execute(t, VersionCmd(found, "1.0.0"), "version", "--json")
	var v versionInfo
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || v != (versionInfo{CLI: "1.0.0", Kit: "1.0.0", KitDir: "/kit", KitSource: "env"}) {
		t.Errorf("json = %q, %v", out, err)
	}
	missing := application.NewService(fakeLocator{err: application.ErrNotFound}, nil)
	out, err = execute(t, VersionCmd(missing, "1.0.0"), "version")
	if err != nil || !strings.HasPrefix(out, "aps 1.0.0\nkit: not found") {
		t.Errorf("missing kit: %q, %v", out, err)
	}
	out, err = execute(t, VersionCmd(missing, "1.0.0"), "version", "--json")
	v = versionInfo{}
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || v.Kit != "" || v.KitError == "" {
		t.Errorf("missing kit json: %q, %v", out, err)
	}
	other := application.NewService(fakeLocator{err: errors.New("disk on fire")}, nil)
	if _, err := execute(t, VersionCmd(other, "1.0.0"), "version"); exitCode(err) != sharedkernel.ExitUsage {
		t.Errorf("unexpected locator error: exit %d", exitCode(err))
	}
}

func TestFlagCompletion(t *testing.T) {
	t.Parallel()
	svc := application.NewService(fakeLocator{kit: testKit}, &fakeRunner{})
	out, err := execute(t, NewCmd(svc), cobra.ShellCompRequestCmd, "new", "--lang", "")
	if err != nil || !strings.Contains(out, "python\n") || !strings.Contains(out, "rust\n") {
		t.Errorf("completion = %q, %v", out, err)
	}
}

// TestFlagsMatchScaffoldScript guards against drift between aps new and scaffold.sh: every option
// scaffold.sh parses must be an aps new flag, and the reverse.
func TestFlagsMatchScaffoldScript(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "skills", "agentic-project-standard", "scaffold.sh"))
	if err != nil {
		t.Fatal(err)
	}
	inScript := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s+--([a-z][a-z-]*)\)`).FindAllStringSubmatch(string(src), -1) {
		inScript[m[1]] = true
	}
	delete(inScript, "version") // aps version reports it
	inCLI := map[string]bool{}
	for _, f := range ScaffoldFlags() {
		inCLI[f.Name] = true
		takesValue := regexp.MustCompile(`--` + regexp.QuoteMeta(f.Name) + `\)[^\n]*shift 2`).MatchString(string(src))
		if takesValue == f.Bool {
			t.Errorf("--%s: aps says bool=%v, but scaffold.sh shift 2 = %v", f.Name, f.Bool, takesValue)
		}
	}
	if !reflect.DeepEqual(keys(inScript), keys(inCLI)) {
		t.Errorf("scaffold.sh options %v\naps new flags      %v", keys(inScript), keys(inCLI))
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
