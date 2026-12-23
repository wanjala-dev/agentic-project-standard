// Package kit is the public API of the kit module: `aps new` (the scaffolding engine), `aps doctor` (the
// doctor module) and `aps version`, plus the hidden commands scaffold.sh and doctor.sh hand their
// command lines to. Other packages import only this one.
package kit

import (
	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/api"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/infrastructure"
)

// EnvVar names the environment variable that points at a kit directory.
const EnvVar = infrastructure.EnvVar

// Config is what main passes in.
type Config struct {
	Getenv          func(string) string
	CLIVersion      string
	EmbeddedVersion string // the VERSION of the kit embedded in the binary
	Engine          application.Engine
	Doctor          application.DoctorEngine
}

// Commands returns the module's commands.
func Commands(c Config) []*cobra.Command {
	svc := application.NewService(infrastructure.Locator{Getenv: c.Getenv}, c.Engine, c.Doctor, c.EmbeddedVersion)
	return []*cobra.Command{api.NewCmd(svc), api.DoctorCmd(svc), api.VersionCmd(svc, c.CLIVersion), api.ScaffoldScriptCmd(svc), api.DoctorScriptCmd(svc)}
}
