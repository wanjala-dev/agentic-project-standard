// Package kit is the public API of the kit module: scaffolding projects and auditing repos with the
// agentic-project-standard kit's own scripts (scaffold.sh, doctor.sh). Other packages import only this one.
package kit

import (
	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/api"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/infrastructure"
)

// ScriptRunner is the port the module needs to run the kit's scripts.
type ScriptRunner = application.ScriptRunner

// EnvVar names the environment variable that points at a kit directory.
const EnvVar = infrastructure.EnvVar

// Config is what main passes in.
type Config struct {
	Runner     ScriptRunner
	Getenv     func(string) string
	Executable string // path of the running binary, to find a kit beside it
	CLIVersion string
	Engine     application.Engine       // the Go scaffolding engine, for `aps new --engine go` (nil: not offered)
	Doctor     application.DoctorEngine // the Go doctor, for `aps doctor --engine go` (nil: not offered)
}

// Commands returns the module's commands: new, doctor and version.
func Commands(c Config) []*cobra.Command {
	loc := infrastructure.Locator{Getenv: c.Getenv, Executable: c.Executable}
	svc := application.NewService(loc, c.Runner)
	if c.Engine != nil {
		svc.WithEngine(c.Engine, loc)
	}
	if c.Doctor != nil {
		svc.WithDoctor(c.Doctor, loc)
	}
	return []*cobra.Command{api.NewCmd(svc), api.DoctorCmd(svc), api.VersionCmd(svc, c.CLIVersion)}
}
