// Package application holds the kit module's use cases: scaffold a project (the scaffolding module's
// engine), audit a repository (the doctor module) and report the kit's version. They decide which kit
// to use, the one embedded in the binary or the directory asked for with --kit or $APS_KIT_DIR, and
// build the command line.
package application

import (
	"context"
	"errors"
	"fmt"
)

// ErrNotFound means the kit asked for (--kit, $APS_KIT_DIR) is not a kit.
var ErrNotFound = errors.New("agentic-project-standard kit not found")

// Kit is the kit a command uses.
type Kit struct {
	Dir     string // the kit directory ("" for the embedded kit)
	Version string // its VERSION
	Source  string // "flag", "env" or "embedded"
}

// Locator finds a kit only when one was asked for (--kit, then $APS_KIT_DIR); ok is false when neither
// is set, and the embedded kit is used.
type Locator interface {
	Override(explicit string) (k Kit, ok bool, err error)
}

// Engine is the scaffolding engine, run with scaffold.sh's command line. kitDir "" is the embedded kit.
type Engine interface {
	Scaffold(ctx context.Context, kitDir, workDir string, args []string) int
}

// DoctorEngine is doctor, run with doctor.sh's command line. kitDir "" is the embedded kit.
type DoctorEngine interface {
	Run(ctx context.Context, kitDir, workDir string, args []string) int
}

// Flag is one scaffold option the user set. Bool options have no value.
type Flag struct {
	Name  string
	Value string
	Bool  bool
}

// ScaffoldCommand asks for a scaffold.
type ScaffoldCommand struct {
	KitDir  string // --kit, "" for $APS_KIT_DIR or the embedded kit
	WorkDir string // a relative Target is relative to it ("" = current)
	Target  string // project directory, "" for the interactive mode
	Flags   []Flag // in the order to pass them
}

// DoctorCommand asks for an audit.
type DoctorCommand struct {
	KitDir  string
	WorkDir string
	Target  string // repo to audit, "" for the working directory
	JSON    bool
}

// Service runs the kit's use cases.
type Service struct {
	locator  Locator
	engine   Engine
	doctor   DoctorEngine
	embedded string // the embedded kit's version
}

// NewService wires the use cases to their ports.
func NewService(l Locator, e Engine, d DoctorEngine, embeddedVersion string) *Service {
	return &Service{locator: l, engine: e, doctor: d, embedded: embeddedVersion}
}

// Info reports which kit a command would use.
func (s *Service) Info(explicit string) (Kit, error) {
	k, ok, err := s.locator.Override(explicit)
	if err != nil {
		return Kit{}, fmt.Errorf("locating the kit: %w", err)
	}
	if !ok {
		return Kit{Version: s.embedded, Source: "embedded"}, nil
	}
	return k, nil
}

func (s *Service) kitDir(explicit string) (string, error) {
	k, err := s.Info(explicit)
	return k.Dir, err
}

// Scaffold scaffolds a project and returns the exit code.
func (s *Service) Scaffold(ctx context.Context, c ScaffoldCommand) (int, error) {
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
	return s.ScaffoldArgs(ctx, c.KitDir, c.WorkDir, args)
}

// ScaffoldArgs scaffolds with scaffold.sh's command line, verbatim (what scaffold.sh runs).
func (s *Service) ScaffoldArgs(ctx context.Context, explicit, workDir string, args []string) (int, error) {
	dir, err := s.kitDir(explicit)
	if err != nil {
		return 0, err
	}
	return s.engine.Scaffold(ctx, dir, workDir, args), nil
}

// Doctor audits a repository and returns the exit code (0 no failures, 1 failures, 2 usage).
func (s *Service) Doctor(ctx context.Context, c DoctorCommand) (int, error) {
	var args []string
	if c.JSON {
		args = append(args, "--json")
	}
	if c.Target != "" {
		args = append(args, c.Target)
	}
	return s.DoctorArgs(ctx, c.KitDir, c.WorkDir, args)
}

// DoctorArgs audits with doctor.sh's command line, verbatim (what doctor.sh runs).
func (s *Service) DoctorArgs(ctx context.Context, explicit, workDir string, args []string) (int, error) {
	dir, err := s.kitDir(explicit)
	if err != nil {
		return 0, err
	}
	return s.doctor.Run(ctx, dir, workDir, args), nil
}
