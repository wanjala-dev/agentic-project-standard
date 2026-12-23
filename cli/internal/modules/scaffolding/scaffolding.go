// Package scaffolding is the public API of the scaffolding module: the Go engine that scaffolds a
// project from the kit's manifests (kit.toml and the manifest beside each layer). The kit is embedded in
// the binary; a kit directory can be passed instead for kit development. Other packages import only this one.
package scaffolding

import (
	"context"
	"io"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/domain"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/infrastructure"
)

// Config is what main passes in.
type Config struct {
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	StdinTerminal bool   // show prompts (interactive mode) only on a terminal
	Revision      string // the VCS revision the binary was built from, recorded in the stamp
}

// OptionNames lists every option of the scaffold command line (scaffold.sh's and aps new's).
func OptionNames() []string { return domain.OptionNames() }

// Engine scaffolds projects.
type Engine struct {
	cfg Config
	svc *application.Service
}

// New wires the engine to the embedded kit (or a kit directory), the disk and git.
func New(c Config) *Engine {
	return &Engine{cfg: c, svc: application.NewService(infrastructure.Kits{}, infrastructure.Disk{}, infrastructure.Git{})}
}

// Scaffold runs one scaffold with scaffold.sh's command line and returns its exit code. kitDir "" uses
// the kit embedded in the binary; workDir "" the current directory.
func (e *Engine) Scaffold(ctx context.Context, kitDir, workDir string, args []string) int {
	return e.svc.Scaffold(ctx, application.Request{
		KitDir: kitDir, WorkDir: workDir, Args: args,
		Stdin: e.cfg.Stdin, Stdout: e.cfg.Stdout, Stderr: e.cfg.Stderr,
		StdinTerminal: e.cfg.StdinTerminal, Revision: e.cfg.Revision,
	})
}
