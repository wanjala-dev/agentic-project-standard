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

// Engine is the Go scaffolding engine (the scaffolding module), run with scaffold.sh's command line.
// kitDir "" means the kit embedded in the binary.
type Engine interface {
	Scaffold(ctx context.Context, kitDir, workDir string, args []string) int
}

// DoctorEngine is the Go doctor (the doctor module), run with doctor.sh's command line. kitDir "" means
// the kit embedded in the binary.
type DoctorEngine interface {
	Run(ctx context.Context, kitDir, workDir string, args []string) int
}

// OverrideLocator finds a kit only when one was asked for (--kit or $APS_KIT_DIR); ok is false when
// neither is set, so the engine uses its embedded kit instead of looking beside the binary.
type OverrideLocator interface {
	Override(explicit string) (k Kit, ok bool, err error)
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
	Engine  bool   // run the Go engine instead of scaffold.sh (preview, until the engine replaces it)
}

// DoctorCommand asks for a doctor.sh run.
type DoctorCommand struct {
	KitDir  string
	WorkDir string
	Target  string // repo to audit, "" for the working directory
	JSON    bool
	Engine  bool // run the Go doctor instead of doctor.sh (preview, until it replaces it)
}

// Service runs the kit's use cases.
type Service struct {
	locator   Locator
	runner    ScriptRunner
	engine    Engine
	doctor    DoctorEngine
	overrides OverrideLocator
}

// NewService wires the use cases to their ports.
func NewService(l Locator, r ScriptRunner) *Service { return &Service{locator: l, runner: r} }

// WithEngine adds the Go scaffolding engine, for ScaffoldCommand.Engine.
func (s *Service) WithEngine(e Engine, o OverrideLocator) *Service {
	s.engine, s.overrides = e, o
	return s
}

// WithDoctor adds the Go doctor, for DoctorCommand.Engine.
func (s *Service) WithDoctor(d DoctorEngine, o OverrideLocator) *Service {
	s.doctor, s.overrides = d, o
	return s
}

// ErrNoEngine means the engine was asked for but isn't wired in.
var ErrNoEngine = errors.New("the Go scaffolding engine is not available in this build")

// Scaffold runs scaffold.sh with the requested options and returns its exit code.
func (s *Service) Scaffold(ctx context.Context, c ScaffoldCommand) (int, error) {
	args := scaffoldArgs(c)
	if c.Engine {
		if s.engine == nil || s.overrides == nil {
			return 0, ErrNoEngine
		}
		k, ok, err := s.overrides.Override(c.KitDir)
		if err != nil {
			return 0, fmt.Errorf("locating the kit: %w", err)
		}
		dir := ""
		if ok {
			dir = k.Dir
		}
		return s.engine.Scaffold(ctx, dir, c.WorkDir, args), nil
	}
	k, err := s.locator.Locate(c.KitDir)
	if err != nil {
		return 0, fmt.Errorf("locating the kit: %w", err)
	}
	return s.exec(ctx, k, "scaffold.sh", c.WorkDir, args)
}

// scaffoldArgs is scaffold.sh's command line for a scaffold command.
func scaffoldArgs(c ScaffoldCommand) []string {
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
	return args
}

// Doctor runs doctor.sh and returns its exit code (0 no failures, 1 failures, 2 usage).
func (s *Service) Doctor(ctx context.Context, c DoctorCommand) (int, error) {
	var args []string
	if c.JSON {
		args = append(args, "--json")
	}
	if c.Target != "" {
		args = append(args, c.Target)
	}
	if c.Engine {
		if s.doctor == nil || s.overrides == nil {
			return 0, ErrNoEngine
		}
		k, ok, err := s.overrides.Override(c.KitDir)
		if err != nil {
			return 0, fmt.Errorf("locating the kit: %w", err)
		}
		dir := ""
		if ok {
			dir = k.Dir
		}
		return s.doctor.Run(ctx, dir, c.WorkDir, args), nil
	}
	k, err := s.locator.Locate(c.KitDir)
	if err != nil {
		return 0, fmt.Errorf("locating the kit: %w", err)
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
