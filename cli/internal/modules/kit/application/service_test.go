package application

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeLocator struct {
	kit      Kit
	ok       bool
	err      error
	explicit string
}

func (f *fakeLocator) Override(explicit string) (Kit, bool, error) {
	f.explicit = explicit
	return f.kit, f.ok, f.err
}

type fakeEngine struct {
	kitDir, workDir string
	args            []string
}

func (f *fakeEngine) Scaffold(_ context.Context, kitDir, workDir string, args []string) int {
	f.kitDir, f.workDir, f.args = kitDir, workDir, args
	return 3
}

func (f *fakeEngine) Run(_ context.Context, kitDir, workDir string, args []string) int {
	f.kitDir, f.workDir, f.args = kitDir, workDir, args
	return 1
}

var testKit = Kit{Dir: "/kit", Version: "1.0.0", Source: "flag"}

func TestScaffold(t *testing.T) {
	e := &fakeEngine{}
	svc := NewService(&fakeLocator{}, e, e, "9.9.9")
	code, err := svc.Scaffold(t.Context(), ScaffoldCommand{WorkDir: "/w", Target: "svc", Flags: []Flag{{Name: "lang", Value: "go"}, {Name: "json", Bool: true}}})
	if err != nil || code != 3 || e.kitDir != "" || e.workDir != "/w" || !reflect.DeepEqual(e.args, []string{"--lang", "go", "--json", "svc"}) {
		t.Errorf("embedded kit: %d %v %+v", code, err, e)
	}
	l := &fakeLocator{kit: testKit, ok: true}
	if _, err := NewService(l, e, e, "9").scaffoldArgs(t.Context(), "/x", "", []string{"--lang", "python", "d"}); err != nil || e.kitDir != "/kit" || l.explicit != "/x" {
		t.Errorf("kit directory: %v %q", err, e.kitDir)
	}
	if _, err := NewService(&fakeLocator{err: ErrNotFound}, e, e, "9").Scaffold(t.Context(), ScaffoldCommand{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad kit: %v", err)
	}
}

func TestDoctor(t *testing.T) {
	e := &fakeEngine{}
	code, err := NewService(&fakeLocator{}, e, e, "9").Doctor(t.Context(), DoctorCommand{WorkDir: "/w", Target: "repo", JSON: true})
	if err != nil || code != 1 || !reflect.DeepEqual(e.args, []string{"--json", "repo"}) || e.workDir != "/w" {
		t.Errorf("%d %v %+v", code, err, e)
	}
	if _, err := NewService(&fakeLocator{err: ErrNotFound}, e, e, "9").Doctor(t.Context(), DoctorCommand{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad kit: %v", err)
	}
}

func TestInfo(t *testing.T) {
	k, err := NewService(&fakeLocator{}, nil, nil, "9.9.9").Info("")
	if err != nil || k != (Kit{Version: "9.9.9", Source: "embedded"}) {
		t.Errorf("embedded: %+v %v", k, err)
	}
	if k, err := NewService(&fakeLocator{kit: testKit, ok: true}, nil, nil, "9").Info(""); err != nil || k != testKit {
		t.Errorf("override: %+v %v", k, err)
	}
}
