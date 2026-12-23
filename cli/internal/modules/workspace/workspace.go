// Package workspace is the public API of the workspace module: working inside a scaffolded project
// through its own scripts (scripts/check.sh, scripts/new-module.sh). Other packages import only this one.
package workspace

import (
	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/api"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/infrastructure"
)

// ScriptRunner is the port the module needs to run a project's scripts.
type ScriptRunner = application.ScriptRunner

// Config is what main passes in.
type Config struct {
	Runner ScriptRunner
	Getenv func(string) string
}

// Commands returns the module's commands: check and add.
func Commands(c Config) []*cobra.Command {
	svc := application.NewService(infrastructure.Projects{}, c.Runner)
	return []*cobra.Command{api.CheckCmd(svc, c.Getenv), api.AddCmd(svc)}
}
