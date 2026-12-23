package application

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

type fakeLocator struct {
	kit      Kit
	err      error
	explicit string
}

func (f *fakeLocator) Locate(explicit string) (Kit, error) {
	f.explicit = explicit
	return f.kit, f.err
}

type fakeRunner struct {
	code int
	err  error
	got  sharedkernel.Invocation
}

func (f *fakeRunner) Run(_ context.Context, inv sharedkernel.Invocation) (int, error) {
	f.got = inv
	return f.code, f.err
}

var testKit = Kit{Dir: filepath.FromSlash("/kit"), Version: "1.0.0", Source: "flag"}

func TestScaffoldBuildsArguments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cmd  ScaffoldCommand
		want []string
	}{
		{"target only", ScaffoldCommand{Target: "svc"}, []string{"svc"}},
		{"interactive (no target)", ScaffoldCommand{}, []string{}},
		{"flags in order, then target", ScaffoldCommand{Target: "svc", Flags: []Flag{
			{Name: "lang", Value: "go"}, {Name: "ddd", Bool: true}, {Name: "name", Value: "my svc"},
		}}, []string{"--lang", "go", "--ddd", "--name", "my svc", "svc"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loc, run := &fakeLocator{kit: testKit}, &fakeRunner{code: 1}
			tc.cmd.KitDir, tc.cmd.WorkDir = "/given", "/work"
			code, err := NewService(loc, run).Scaffold(t.Context(), tc.cmd)
			if err != nil || code != 1 {
				t.Fatalf("Scaffold = (%d, %v), want the script's exit code 1", code, err)
			}
			if !reflect.DeepEqual(run.got.Args, tc.want) {
				t.Errorf("args = %q, want %q", run.got.Args, tc.want)
			}
			if run.got.Script != filepath.Join(testKit.Dir, "scaffold.sh") || run.got.Dir != "/work" || loc.explicit != "/given" {
				t.Errorf("invocation %+v, locator got %q", run.got, loc.explicit)
			}
		})
	}
}

func TestDoctorBuildsArguments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		cmd  DoctorCommand
		want []string
	}{
		{DoctorCommand{}, nil},
		{DoctorCommand{JSON: true}, []string{"--json"}},
		{DoctorCommand{JSON: true, Target: "repo"}, []string{"--json", "repo"}},
		{DoctorCommand{Target: "repo"}, []string{"repo"}},
	}
	for _, tc := range tests {
		run := &fakeRunner{code: 2}
		code, err := NewService(&fakeLocator{kit: testKit}, run).Doctor(t.Context(), tc.cmd)
		if err != nil || code != 2 {
			t.Fatalf("Doctor = (%d, %v)", code, err)
		}
		if !reflect.DeepEqual(run.got.Args, tc.want) || run.got.Script != filepath.Join(testKit.Dir, "doctor.sh") {
			t.Errorf("%+v: invocation %+v, want args %q", tc.cmd, run.got, tc.want)
		}
	}
}

func TestErrorsAreWrapped(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	notFound := NewService(&fakeLocator{err: ErrNotFound}, &fakeRunner{})
	if _, err := notFound.Scaffold(t.Context(), ScaffoldCommand{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Scaffold: %v", err)
	}
	if _, err := notFound.Doctor(t.Context(), DoctorCommand{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Doctor: %v", err)
	}
	if _, err := notFound.Info(""); !errors.Is(err, ErrNotFound) {
		t.Errorf("Info: %v", err)
	}
	broken := NewService(&fakeLocator{kit: testKit}, &fakeRunner{err: boom})
	if _, err := broken.Scaffold(t.Context(), ScaffoldCommand{}); !errors.Is(err, boom) {
		t.Errorf("runner error: %v", err)
	}
	if k, err := NewService(&fakeLocator{kit: testKit}, nil).Info(""); err != nil || k != testKit {
		t.Errorf("Info = (%+v, %v)", k, err)
	}
}
