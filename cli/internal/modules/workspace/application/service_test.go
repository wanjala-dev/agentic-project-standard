package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

type fakeProjects struct {
	rootErr, scriptErr, offersErr error
	offers                        bool
}

func (f fakeProjects) Root(string) (string, error) { return "/p", f.rootErr }
func (f fakeProjects) Script(root, name string) (string, error) {
	return root + "/scripts/" + name, f.scriptErr
}
func (f fakeProjects) Offers(string, string) (bool, error) { return f.offers, f.offersErr }

type fakeRunner struct {
	code   int
	err    error
	output string
	got    sharedkernel.Invocation
}

func (f *fakeRunner) Run(_ context.Context, inv sharedkernel.Invocation) (int, error) {
	f.got = inv
	return f.code, f.err
}

func (f *fakeRunner) Output(_ context.Context, inv sharedkernel.Invocation) (string, int, error) {
	f.got = inv
	return f.output, f.code, f.err
}

func TestCheck(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cmd      CheckCommand
		wantArgs []string
		wantEnv  []string
	}{
		{"all steps", CheckCommand{}, nil, nil},
		{"named steps", CheckCommand{Steps: []string{"format", "lint"}}, []string{"format", "lint"}, nil},
		{"list", CheckCommand{List: true}, []string{"--list"}, nil},
		{"keep going", CheckCommand{KeepGoing: true}, nil, []string{"CHECK_KEEP_GOING=1"}},
		{"skip adds to the inherited CHECK_SKIP", CheckCommand{Skip: []string{"image", "vulns"}, InheritedSkip: "iac"}, nil, []string{"CHECK_SKIP=iac image vulns"}},
		{"skip alone", CheckCommand{Skip: []string{"image"}}, nil, []string{"CHECK_SKIP=image"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := &fakeRunner{code: 1}
			code, err := NewService(fakeProjects{}, run).Check(t.Context(), tc.cmd)
			if err != nil || code != 1 {
				t.Fatalf("Check = (%d, %v), want check.sh's 1", code, err)
			}
			want := sharedkernel.Invocation{Script: "/p/scripts/check.sh", Args: tc.wantArgs, Dir: "/p", Env: tc.wantEnv}
			if !reflect.DeepEqual(run.got, want) {
				t.Errorf("invocation %+v, want %+v", run.got, want)
			}
		})
	}
}

func TestCheckErrors(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	if _, err := NewService(fakeProjects{}, &fakeRunner{}).Check(t.Context(), CheckCommand{List: true, Steps: []string{"x"}}); err == nil {
		t.Error("--list with steps: want an error")
	}
	if _, err := NewService(fakeProjects{rootErr: ErrNotInProject}, &fakeRunner{}).Check(t.Context(), CheckCommand{}); !errors.Is(err, ErrNotInProject) {
		t.Errorf("not in project: %v", err)
	}
	if _, err := NewService(fakeProjects{scriptErr: boom}, &fakeRunner{}).Check(t.Context(), CheckCommand{}); !errors.Is(err, boom) {
		t.Errorf("missing script: %v", err)
	}
	if _, err := NewService(fakeProjects{}, &fakeRunner{err: boom}).Check(t.Context(), CheckCommand{}); !errors.Is(err, boom) {
		t.Errorf("runner: %v", err)
	}
}

func TestSteps(t *testing.T) {
	t.Parallel()
	run := &fakeRunner{output: "format\nlint\ntest\n"}
	if got := NewService(fakeProjects{}, run).Steps(t.Context(), "."); !reflect.DeepEqual(got, []string{"format", "lint", "test"}) {
		t.Errorf("Steps = %q", got)
	}
	if !reflect.DeepEqual(run.got.Args, []string{"--list"}) {
		t.Errorf("args %q", run.got.Args)
	}
	for _, s := range []*Service{
		NewService(fakeProjects{rootErr: ErrNotInProject}, &fakeRunner{}),
		NewService(fakeProjects{}, &fakeRunner{code: 2, output: "x"}),
		NewService(fakeProjects{}, &fakeRunner{err: errors.New("boom"), output: "x"}),
	} {
		if got := s.Steps(t.Context(), "."); got != nil {
			t.Errorf("Steps = %q, want nil", got)
		}
	}
}

func TestAddModule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cmd  AddModuleCommand
		want []string
	}{
		{"plain", AddModuleCommand{Name: "orders"}, []string{"orders"}},
		{"domain", AddModuleCommand{Name: "orders", Domain: true}, []string{"orders", "--domain"}},
		{"domain first, then persistence", AddModuleCommand{Name: "billing", Domain: true, Persistence: true}, []string{"billing", "--domain", "--persistence"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := &fakeRunner{code: 1}
			code, err := NewService(fakeProjects{offers: true}, run).AddModule(t.Context(), tc.cmd)
			if err != nil || code != 1 {
				t.Fatalf("AddModule = (%d, %v)", code, err)
			}
			if !reflect.DeepEqual(run.got.Args, tc.want) || run.got.Script != "/p/scripts/new-module.sh" || run.got.Dir != "/p" {
				t.Errorf("invocation %+v, want args %q", run.got, tc.want)
			}
		})
	}
}

func TestAddModuleRefusesUnsupportedPersistence(t *testing.T) {
	t.Parallel()
	run := &fakeRunner{}
	_, err := NewService(fakeProjects{offers: false}, run).AddModule(t.Context(), AddModuleCommand{Name: "x", Persistence: true})
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
	if run.got.Script != "" {
		t.Error("the script ran anyway")
	}
	boom := errors.New("boom")
	if _, err := NewService(fakeProjects{offersErr: boom}, run).AddModule(t.Context(), AddModuleCommand{Name: "x", Persistence: true}); !errors.Is(err, boom) {
		t.Errorf("read error: %v", err)
	}
	if _, err := NewService(fakeProjects{rootErr: ErrNotInProject}, run).AddModule(t.Context(), AddModuleCommand{Name: "x"}); !errors.Is(err, ErrNotInProject) {
		t.Errorf("not in project: %v", err)
	}
}
