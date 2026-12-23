// Package doctor is the public API of the doctor module: the Go implementation of doctor.sh, which
// audits a repository against the standard. Other packages import only this one.
package doctor

import (
	"context"
	"io"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor/infrastructure"
)

// Config is what main passes in.
type Config struct {
	Stdout, Stderr io.Writer
}

// Doctor audits repositories.
type Doctor struct {
	cfg Config
	svc *application.Service
}

// New wires doctor to the disk, git and the embedded kit (or a kit directory).
func New(c Config) *Doctor {
	return &Doctor{cfg: c, svc: application.NewService(infrastructure.Disk{}, infrastructure.Kits{})}
}

// Run audits with doctor.sh's command line and returns its exit code. kitDir "" uses the embedded kit.
func (d *Doctor) Run(ctx context.Context, kitDir, workDir string, args []string) int {
	return d.svc.Run(ctx, application.Request{KitDir: kitDir, WorkDir: workDir, Args: args, Stdout: d.cfg.Stdout, Stderr: d.cfg.Stderr})
}
