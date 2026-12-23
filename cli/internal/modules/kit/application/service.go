// Package application holds the kit module's use cases (scaffold a project, audit a repo, report the
// kit's version) and the ports they need. The kit's bash scripts stay the source of truth: these use
// cases only decide which kit to run and with which arguments.
package application

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// ErrNotFound means no kit could be located.
var ErrNotFound = errors.New("agentic-project-standard kit not found")

// Kit is a located kit directory.
type Kit struct {
	Dir     string // absolute path of the directory holding scaffold.sh, doctor.sh and VERSION
	Version string // contents of VERSION
	Source  string // how it was found: "flag", "env" or "executable"
}

// Locator finds the kit. explicit is the --kit flag ("" when not given).
type Locator interface {
	Locate(explicit string) (Kit, error)
}

// ScriptRunner runs a bash script with the user's terminal and returns its exit code.
type ScriptRunner interface {
	Run(ctx context.Context, inv sharedkernel.Invocation) (int, error)
}

// Flag is one scaffold.sh option the user set. Bool options have no value.
type Flag struct {
	Name  string
	Value string
	Bool  bool
}

// ScaffoldCommand asks for a scaffold.sh run.
type ScaffoldCommand struct {
	KitDir  string // --kit, "" for the default lookup
	WorkDir string // directory to run in ("" = current); a relative Target is relative to it
	Target  string // project directory, "" for scaffold.sh's interactive mode
	Flags   []Flag // in the order to pass them
}

// DoctorCommand asks for a doctor.sh run.
type DoctorCommand struct {
	KitDir  string
	WorkDir string
	Target  string // repo to audit, "" for the working directory
	JSON    bool
}

// Service runs the kit's use cases.
type Service struct {
	locator Locator
	runner  ScriptRunner
}

// NewService wires the use cases to their ports.
func NewService(l Locator, r ScriptRunner) *Service { return &Service{locator: l, runner: r} }

// Scaffold runs scaffold.sh with the requested options and returns its exit code.
func (s *Service) Scaffold(ctx context.Context, c ScaffoldCommand) (int, error) {
	k, err := s.locator.Locate(c.KitDir)
	if err != nil {
		return 0, fmt.Errorf("locating the kit: %w", err)
	}
	args := make([]string, 0, 2*len(c.Flags)+1)
	for _, f := range c.Flags {
		if f.Bool {
			args = append(args, "--"+f.Name)
			continue
		}
		args = append(args, "--"+f.Name, f.Value)
	}
	if c.Target != "" {
		args = append(args, c.Target)
	}
	return s.exec(ctx, k, "scaffold.sh", c.WorkDir, args)
}

// Doctor runs doctor.sh and returns its exit code (0 no failures, 1 failures, 2 usage).
func (s *Service) Doctor(ctx context.Context, c DoctorCommand) (int, error) {
	k, err := s.locator.Locate(c.KitDir)
	if err != nil {
		return 0, fmt.Errorf("locating the kit: %w", err)
	}
	var args []string
	if c.JSON {
		args = append(args, "--json")
	}
	if c.Target != "" {
		args = append(args, c.Target)
	}
	return s.exec(ctx, k, "doctor.sh", c.WorkDir, args)
}

// Info reports which kit would run.
func (s *Service) Info(kitDir string) (Kit, error) {
	k, err := s.locator.Locate(kitDir)
	if err != nil {
		return Kit{}, fmt.Errorf("locating the kit: %w", err)
	}
	return k, nil
}

func (s *Service) exec(ctx context.Context, k Kit, script, dir string, args []string) (int, error) {
	code, err := s.runner.Run(ctx, sharedkernel.Invocation{Script: filepath.Join(k.Dir, script), Args: args, Dir: dir})
	if err != nil {
		return 0, fmt.Errorf("running %s: %w", script, err)
	}
	return code, nil
}
