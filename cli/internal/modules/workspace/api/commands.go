// Package api is the workspace module's driving adapter: the `aps check` and `aps add module` commands.
// It stays thin: parse flags into a typed command, call the use case, map the result to an exit code.
package api

import (
	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// start is where to look for the project: -C, or the current directory.
func start(cmd *cobra.Command) string {
	if d, _ := cmd.Flags().GetString(sharedkernel.FlagDir); d != "" {
		return d
	}
	return "."
}

func result(code int, err error) error {
	if err != nil {
		return sharedkernel.Usage(err)
	}
	return sharedkernel.FromScript(code)
}

// CheckCmd is `aps check`. getenv supplies the caller's $CHECK_SKIP, which --skip adds to.
func CheckCmd(svc *application.Service, getenv func(string) string) *cobra.Command {
	var c application.CheckCommand
	steps := func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return svc.Steps(cmd.Context(), start(cmd)), cobra.ShellCompDirectiveNoFileComp
	}
	cmd := &cobra.Command{
		Use:   "check [steps...]",
		Short: "Run the project's gate (scripts/check.sh)",
		Long: "Run scripts/check.sh of the nearest scaffolded project at or above the current directory.\n" +
			"With no steps it runs them all, as CI does. The exit code is check.sh's: 0 passed, 1 a step\n" +
			"failed, 2 an unknown step.",
		Example:           "  aps check\n  aps check format lint\n  aps check --skip image --keep-going\n  aps check --list",
		ValidArgsFunction: steps,
		RunE: func(cmd *cobra.Command, args []string) error {
			c.Start, c.Steps = start(cmd), args
			if getenv != nil {
				c.InheritedSkip = getenv("CHECK_SKIP")
			}
			return result(svc.Check(cmd.Context(), c))
		},
	}
	cmd.Flags().BoolVar(&c.List, "list", false, "list the step names and exit")
	cmd.Flags().BoolVar(&c.KeepGoing, "keep-going", false, "run every step even after one fails (CHECK_KEEP_GOING=1)")
	cmd.Flags().StringSliceVar(&c.Skip, "skip", nil, "steps to skip, added to $CHECK_SKIP (repeat or comma-separate)")
	_ = cmd.RegisterFlagCompletionFunc("skip", steps) // only fails for an unknown flag
	return cmd
}

// AddCmd is `aps add` with its `module` subcommand.
func AddCmd(svc *application.Service) *cobra.Command {
	add := &cobra.Command{
		Use:   "add",
		Short: "Add a part to a scaffolded project",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() }, //nolint:wrapcheck // cobra's own help output
	}
	var c application.AddModuleCommand
	module := &cobra.Command{
		Use:   "module <name>",
		Short: "Create a module (bounded context) that passes the architecture tests (scripts/new-module.sh)",
		Long: "Run the project's scripts/new-module.sh. --domain adds a domain layer, for modules with real\n" +
			"business rules; --persistence (Django projects) adds the module's ORM app.",
		Example: "  aps add module orders --domain\n  aps add module billing --domain --persistence",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c.Start, c.Name = start(cmd), args[0]
			return result(svc.AddModule(cmd.Context(), c))
		},
	}
	module.Flags().BoolVar(&c.Domain, "domain", false, "also create a domain layer")
	module.Flags().BoolVar(&c.Persistence, "persistence", false, "also create the module's ORM app (Django)")
	add.AddCommand(module)
	return add
}
