// Package api is the kit module's driving adapter: the `aps new`, `aps doctor` and `aps version`
// commands, and the hidden ones scaffold.sh and doctor.sh hand their command lines to. It stays thin:
// parse flags into a typed command, call the use case, map the result to an exit code.
package api

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// ScaffoldFlag mirrors one option of the scaffolding engine's command line (scaffold.sh's). A test checks
// the list against the engine's parser, so an option added there and not here (or the reverse) fails.
type ScaffoldFlag struct {
	Name   string
	Bool   bool
	Usage  string
	Values []string // shell-completion candidates; the engine does the validation
}

// ScaffoldFlags returns the scaffold options in the order aps passes them.
func ScaffoldFlags() []ScaffoldFlag {
	return []ScaffoldFlag{
		{Name: "lang", Usage: "language stack", Values: []string{"python", "typescript", "go", "rust", "ruby", "none"}},
		{Name: "iac", Usage: "an infrastructure repo instead of an app (alone: no --lang, --framework, --addons or --deploy)", Values: []string{"opentofu"}},
		{Name: "framework", Usage: "runnable app framework", Values: []string{"none", "django", "flask", "encore", "react", "rails"}},
		{Name: "addons", Usage: "comma list of add-ons", Values: []string{"celery", "ai", "postgres"}},
		{Name: "no-ai", Bool: true, Usage: "django without the ai add-on"},
		{Name: "profile", Usage: "project size", Values: []string{"prototype", "service", "product"}},
		{Name: "ci", Usage: "CI system", Values: []string{"github", "gitlab", "buildkite", "none"}},
		{Name: "deploy", Usage: "deploy target", Values: []string{"none", "k8s"}},
		{Name: "ddd", Bool: true, Usage: "add strategic DDD docs (default: on for product)"},
		{Name: "no-ddd", Bool: true, Usage: "leave out strategic DDD docs"},
		{Name: "agents", Usage: "comma list of agents to write hook config for", Values: []string{"all", "claude", "codex", "cursor", "copilot", "gemini"}},
		{Name: "name", Usage: "project name (default: the directory name)"},
		{Name: "module", Usage: "Go module path (default: example.com/<name>)"},
		{Name: "ai-attribution", Usage: "AI co-author trailers on commits", Values: []string{"none", "allowed"}},
		{Name: "python", Usage: "Python version, e.g. 3.14"},
		{Name: "line-length", Usage: "formatter line length"},
		{Name: "json", Bool: true, Usage: "print a machine-readable result on stdout"},
		{Name: "dry-run", Bool: true, Usage: "show what would be copied or skipped; write nothing"},
		{Name: "restore", Bool: true, Usage: "also write kit files this project deleted (a re-run leaves them out)"},
		{Name: "interactive", Bool: true, Usage: "ask on stdin even when not a terminal"},
	}
}

// globals reads the root command's persistent flags.
func globals(cmd *cobra.Command) (kitDir, workDir string) {
	kitDir, _ = cmd.Flags().GetString(sharedkernel.FlagKit) // "" when the root doesn't define it
	workDir, _ = cmd.Flags().GetString(sharedkernel.FlagDir)
	return kitDir, workDir
}

// result maps a use case's (exit code, error) to the error cobra returns. When the caller asked for JSON,
// a CLI-side failure is also written to stdout as {"error": ...}, so stdout is always a JSON document.
func result(stdout io.Writer, asJSON bool, code int, err error) error {
	if err != nil {
		if asJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]string{"error": err.Error()}) // best effort: the exit code still reports it
		}
		return sharedkernel.Usage(err)
	}
	return sharedkernel.FromScript(code)
}

// NewCmd is `aps new`.
func NewCmd(svc *application.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "new [dir]",
		Short: "Scaffold a project from the kit",
		Long: "Scaffold a project into dir. It never overwrites: existing files are listed as skipped.\n" +
			"With no dir it asks on the terminal. The kit is the one embedded in aps, unless --kit or\n" +
			"$" + "APS_KIT_DIR names a kit directory. scaffold.sh runs exactly this.",
		Example: "  aps new my-svc --lang go --profile product\n" +
			"  aps new api --framework django --deploy k8s --json\n" +
			"  aps new site --lang typescript --dry-run",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kitDir, workDir := globals(cmd)
			c := application.ScaffoldCommand{KitDir: kitDir, WorkDir: workDir, Flags: setFlags(cmd)}
			if len(args) == 1 {
				c.Target = args[0]
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			code, err := svc.Scaffold(cmd.Context(), c)
			return result(cmd.OutOrStdout(), asJSON, code, err)
		},
	}
	for _, f := range ScaffoldFlags() {
		if f.Bool {
			cmd.Flags().Bool(f.Name, false, f.Usage)
			continue
		}
		cmd.Flags().String(f.Name, "", f.Usage)
		if f.Values != nil {
			_ = cmd.RegisterFlagCompletionFunc(f.Name, cobra.FixedCompletions(f.Values, cobra.ShellCompDirectiveNoFileComp)) // only fails for an unknown flag
		}
	}
	cmd.MarkFlagsMutuallyExclusive("ddd", "no-ddd")
	return cmd
}

// setFlags returns the scaffold options the user set, in ScaffoldFlags order.
func setFlags(cmd *cobra.Command) []application.Flag {
	var out []application.Flag
	for _, f := range ScaffoldFlags() {
		fl := cmd.Flags().Lookup(f.Name)
		if fl == nil || !fl.Changed {
			continue
		}
		if f.Bool {
			if fl.Value.String() == "true" { // --json=false means "not set"
				out = append(out, application.Flag{Name: f.Name, Bool: true})
			}
			continue
		}
		out = append(out, application.Flag{Name: f.Name, Value: fl.Value.String()})
	}
	return out
}

// DoctorCmd is `aps doctor`.
func DoctorCmd(svc *application.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor [dir]",
		Short: "Audit a repo against the standard",
		Long: "Check whether a repo meets the standard, and say how to fix what doesn't. Read-only.\n" +
			"Exit code: 0 = no failures (warnings allowed), 1 = at least one failure, 2 = usage error.\n" +
			"doctor.sh runs exactly this.",
		Example: "  aps doctor\n  aps doctor ../svc --json",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kitDir, workDir := globals(cmd)
			c := application.DoctorCommand{KitDir: kitDir, WorkDir: workDir, JSON: asJSON}
			if len(args) == 1 {
				c.Target = args[0]
			}
			code, err := svc.Doctor(cmd.Context(), c)
			return result(cmd.OutOrStdout(), asJSON, code, err)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable report on stdout")
	return cmd
}

// ScaffoldScriptCmd is what scaffold.sh runs: its command line, verbatim (the legacy positional form,
// --help and --version included). Hidden: people and agents use scaffold.sh or aps new.
func ScaffoldScriptCmd(svc *application.Service) *cobra.Command {
	return &cobra.Command{
		Use:                "__scaffold [scaffold.sh arguments]",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			code, err := svc.ScaffoldArgs(cmd.Context(), "", "", args)
			return result(cmd.OutOrStdout(), false, code, err)
		},
	}
}

// DoctorScriptCmd is what doctor.sh runs: its command line, verbatim.
func DoctorScriptCmd(svc *application.Service) *cobra.Command {
	return &cobra.Command{
		Use:                "__doctor [doctor.sh arguments]",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			code, err := svc.DoctorArgs(cmd.Context(), "", "", args)
			return result(cmd.OutOrStdout(), false, code, err)
		},
	}
}

// versionInfo is `aps version --json`.
type versionInfo struct {
	CLI       string `json:"cli"`
	Kit       string `json:"kit"`
	KitDir    string `json:"kit_dir,omitempty"`
	KitSource string `json:"kit_source"`
}

// VersionCmd is `aps version`.
func VersionCmd(svc *application.Service, cliVersion string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the CLI's version and the version of the kit it uses",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kitDir, _ := globals(cmd)
			k, err := svc.Info(kitDir)
			if err != nil {
				return sharedkernel.Usage(err)
			}
			v := versionInfo{CLI: cliVersion, Kit: k.Version, KitDir: k.Dir, KitSource: k.Source}
			out := cmd.OutOrStdout()
			if asJSON {
				if err := json.NewEncoder(out).Encode(v); err != nil {
					return fmt.Errorf("writing version: %w", err)
				}
				return nil
			}
			text := fmt.Sprintf("aps %s\nkit %s (embedded)\n", v.CLI, v.Kit)
			if v.KitDir != "" {
				text = fmt.Sprintf("aps %s\nkit %s (%s, found via %s)\n", v.CLI, v.Kit, v.KitDir, v.KitSource)
			}
			if _, err := io.WriteString(out, text); err != nil {
				return fmt.Errorf("writing version: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}
