// Package application holds the workspace module's use cases (run a project's gate, add a module to it)
// and the ports they need. A workspace is a scaffolded project; its own scripts (scripts/check.sh,
// scripts/new-module.sh) do the work.
package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// ErrNotInProject means no directory at or above the start has scripts/check.sh.
var ErrNotInProject = errors.New("not inside a scaffolded project (no scripts/check.sh here or in any parent directory)")

// ErrUnsupported means the project's script doesn't offer an option that was asked for.
var ErrUnsupported = errors.New("not supported by this project's script")

// Projects finds scaffolded projects and their scripts.
type Projects interface {
	// Root returns the nearest directory at or above start that has scripts/check.sh.
	Root(start string) (string, error)
	// Script returns the path of scripts/<name> under root, or an error if it is missing.
	Script(root, name string) (string, error)
	// Offers reports whether the script mentions option (its usage line lists the options it parses).
	Offers(script, option string) (bool, error)
}

// ScriptRunner runs a project's script.
type ScriptRunner interface {
	Run(ctx context.Context, inv sharedkernel.Invocation) (int, error)
	Output(ctx context.Context, inv sharedkernel.Invocation) (string, int, error)
}

// CheckCommand asks for a scripts/check.sh run.
type CheckCommand struct {
	Start     string   // directory to search up from
	Steps     []string // steps to run; none = all
	List      bool     // list the step names instead
	KeepGoing bool     // run every step even after a failure (CHECK_KEEP_GOING=1)
	Skip      []string // steps to skip, added to InheritedSkip
	// InheritedSkip is the caller's $CHECK_SKIP, so --skip adds to it instead of replacing it.
	InheritedSkip string
}

// AddModuleCommand asks for a scripts/new-module.sh run.
type AddModuleCommand struct {
	Start       string
	Name        string
	Domain      bool
	Persistence bool
}

// Service runs the workspace use cases.
type Service struct {
	projects Projects
	runner   ScriptRunner
}

// NewService wires the use cases to their ports.
func NewService(p Projects, r ScriptRunner) *Service { return &Service{projects: p, runner: r} }

// Check runs the project's gate and returns its exit code (0 passed, 1 a step failed, 2 unknown step).
func (s *Service) Check(ctx context.Context, c CheckCommand) (int, error) {
	if c.List && len(c.Steps) > 0 {
		return 0, errors.New("--list takes no steps")
	}
	root, script, err := s.script(c.Start, "check.sh")
	if err != nil {
		return 0, err
	}
	args := c.Steps
	if c.List {
		args = []string{"--list"}
	}
	var env []string
	if c.KeepGoing {
		env = append(env, "CHECK_KEEP_GOING=1")
	}
	if len(c.Skip) > 0 {
		env = append(env, "CHECK_SKIP="+strings.TrimSpace(c.InheritedSkip+" "+strings.Join(c.Skip, " ")))
	}
	return s.run(ctx, sharedkernel.Invocation{Script: script, Args: args, Dir: root, Env: env})
}

// Steps returns the gate's step names (for shell completion); nil outside a project.
func (s *Service) Steps(ctx context.Context, start string) []string {
	root, script, err := s.script(start, "check.sh")
	if err != nil {
		return nil
	}
	out, code, err := s.runner.Output(ctx, sharedkernel.Invocation{Script: script, Args: []string{"--list"}, Dir: root})
	if err != nil || code != 0 {
		return nil
	}
	return strings.Fields(out)
}

// AddModule runs the project's new-module.sh and returns its exit code.
func (s *Service) AddModule(ctx context.Context, c AddModuleCommand) (int, error) {
	root, script, err := s.script(c.Start, "new-module.sh")
	if err != nil {
		return 0, err
	}
	args := []string{c.Name}
	if c.Domain {
		args = append(args, "--domain")
	}
	if c.Persistence {
		// Scripts without the option read only "$2" and would silently ignore it: refuse instead.
		ok, err := s.projects.Offers(script, "--persistence")
		if err != nil {
			return 0, fmt.Errorf("reading scripts/new-module.sh: %w", err)
		}
		if !ok {
			return 0, fmt.Errorf("--persistence (Django projects only): %w", ErrUnsupported)
		}
		args = append(args, "--persistence")
	}
	return s.run(ctx, sharedkernel.Invocation{Script: script, Args: args, Dir: root})
}

func (s *Service) script(start, name string) (root, script string, err error) {
	root, err = s.projects.Root(start)
	if err != nil {
		return "", "", fmt.Errorf("finding the project: %w", err)
	}
	script, err = s.projects.Script(root, name)
	if err != nil {
		return "", "", fmt.Errorf("finding scripts/%s: %w", name, err)
	}
	return root, script, nil
}

func (s *Service) run(ctx context.Context, inv sharedkernel.Invocation) (int, error) {
	code, err := s.runner.Run(ctx, inv)
	if err != nil {
		return 0, fmt.Errorf("running %s: %w", inv.Script, err)
	}
	return code, nil
}
