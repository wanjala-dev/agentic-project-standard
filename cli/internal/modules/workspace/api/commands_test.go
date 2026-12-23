package api

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

type fakeProjects struct {
	start  string
	offers bool
}

func (f *fakeProjects) Root(start string) (string, error) {
	f.start = start
	return "/p", nil
}

func (f *fakeProjects) Script(root, name string) (string, error) {
	return root + "/scripts/" + name, nil
}
func (f *fakeProjects) Offers(string, string) (bool, error) { return f.offers, nil }

type fakeRunner struct {
	code int
	got  sharedkernel.Invocation
}

func (f *fakeRunner) Run(_ context.Context, inv sharedkernel.Invocation) (int, error) {
	f.got = inv
	return f.code, nil
}

func (f *fakeRunner) Output(_ context.Context, inv sharedkernel.Invocation) (string, int, error) {
	f.got = inv
	return "format\nlint\n", 0, nil
}

func execute(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "aps", SilenceErrors: true, SilenceUsage: true}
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

func env(vals map[string]string) func(string) string { return func(k string) string { return vals[k] } }

func TestCheckCmd(t *testing.T) {
	t.Parallel()
	proj, run := &fakeProjects{}, &fakeRunner{code: 1}
	svc := application.NewService(proj, run)
	_, err := execute(t, CheckCmd(svc, env(map[string]string{"CHECK_SKIP": "iac"})), "check", "-C", "/w", "format", "--skip", "image,vulns", "--keep-going")
	if exitCode(err) != 1 {
		t.Fatalf("exit %d (%v), want check.sh's 1", exitCode(err), err)
	}
	want := sharedkernel.Invocation{Script: "/p/scripts/check.sh", Args: []string{"format"}, Dir: "/p", Env: []string{"CHECK_KEEP_GOING=1", "CHECK_SKIP=iac image vulns"}}
	if !reflect.DeepEqual(run.got, want) || proj.start != "/w" {
		t.Errorf("invocation %+v from %q, want %+v from /w", run.got, proj.start, want)
	}
	if _, err := execute(t, CheckCmd(svc, nil), "check", "--list", "x"); exitCode(err) != sharedkernel.ExitUsage {
		t.Errorf("--list with steps: exit %d", exitCode(err))
	}
	run.code = 0
	if _, err := execute(t, CheckCmd(svc, nil), "check"); err != nil || proj.start != "." {
		t.Errorf("default start = %q, err %v", proj.start, err)
	}
}

func TestCheckCompletesSteps(t *testing.T) {
	t.Parallel()
	svc := application.NewService(&fakeProjects{}, &fakeRunner{})
	for _, args := range [][]string{{cobra.ShellCompRequestCmd, "check", ""}, {cobra.ShellCompRequestCmd, "check", "--skip", ""}} {
		out, err := execute(t, CheckCmd(svc, nil), args...)
		if err != nil || !strings.HasPrefix(out, "format\nlint\n") {
			t.Errorf("%q: completion %q, %v", args, out, err)
		}
	}
}

func TestAddModuleCmd(t *testing.T) {
	t.Parallel()
	run := &fakeRunner{code: 3}
	svc := application.NewService(&fakeProjects{offers: false}, run)
	if _, err := execute(t, AddCmd(svc), "add", "module", "orders", "--domain"); exitCode(err) != 3 || !reflect.DeepEqual(run.got.Args, []string{"orders", "--domain"}) {
		t.Errorf("exit %d, args %q", exitCode(err), run.got.Args)
	}
	if _, err := execute(t, AddCmd(svc), "add", "module", "orders", "--persistence"); exitCode(err) != sharedkernel.ExitUsage {
		t.Errorf("unsupported --persistence: exit %d", exitCode(err))
	}
	if _, err := execute(t, AddCmd(svc), "add", "module"); err == nil {
		t.Error("no name: want an error")
	}
	if out, err := execute(t, AddCmd(svc), "add"); err != nil || !strings.Contains(out, "module") {
		t.Errorf("aps add: %q, %v", out, err)
	}
}
