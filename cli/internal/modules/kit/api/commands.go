// Package api is the kit module's driving adapter: the `aps new`, `aps doctor` and `aps version`
// commands. It stays thin: parse flags into a typed command, call the use case, map the result to an
// exit code.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// ScaffoldFlag mirrors one option of scaffold.sh. A test checks the list against scaffold.sh's own
// option parser, so an option added to the script and not here (or the reverse) fails the build.
type ScaffoldFlag struct {
	Name   string
	Bool   bool
	Usage  string
	Values []string // shell-completion candidates; scaffold.sh still does the validation
}

// ScaffoldFlags returns scaffold.sh's options in the order aps passes them.
func ScaffoldFlags() []ScaffoldFlag {
	return []ScaffoldFlag{
		{Name: "lang", Usage: "language stack", Values: []string{"python", "typescript", "go", "rust", "ruby", "none"}},
		{Name: "iac", Usage: "an infrastructure repo instead of an app (alone: no --lang, --framework, --addons or --deploy)", Values: []string{"opentofu"}},
		{Name: "framework", Usage: "runnable app framework", Values: []string{"none", "django", "flask", "encore", "rails"}},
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
		Short: "Scaffold a project (runs the kit's scaffold.sh)",
		Long: "Scaffold a project into dir. It never overwrites: existing files are listed as skipped.\n" +
			"Only the flags you set are passed to scaffold.sh, so its defaults apply. With no dir it asks on\n" +
			"the terminal. The output and exit code are scaffold.sh's.",
		Example: "  aps new my-svc --lang go --profile product\n" +
			"  aps new api --framework django --deploy k8s --json\n" +
			"  aps new site --lang typescript --dry-run",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kitDir, workDir := globals(cmd)
			engine, _ := cmd.Flags().GetString(flagEngine)
			if engine != "script" && engine != "go" {
				return sharedkernel.Usage(fmt.Errorf("--%s must be script or go, not %q", flagEngine, engine))
			}
			c := application.ScaffoldCommand{KitDir: kitDir, WorkDir: workDir, Flags: setFlags(cmd), Engine: engine == "go"}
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
	// Preview of the Go engine (the kit embedded in aps, described by manifests); hidden until it
	// replaces scaffold.sh. See docs/adr/0002-scaffolding-engine-in-go-with-manifests.md.
	cmd.Flags().String(flagEngine, "script", "scaffold with scaffold.sh (script) or the Go engine (go)")
	_ = cmd.Flags().MarkHidden(flagEngine) // only fails for an unknown flag
	return cmd
}

// flagEngine selects scaffold.sh or the Go engine.
const flagEngine = "engine"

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
		Short: "Audit a repo against the standard (runs the kit's doctor.sh)",
		Long: "Check whether a repo meets the standard, and say how to fix what doesn't. Read-only.\n" +
			"Exit code: 0 = no failures (warnings allowed), 1 = at least one failure, 2 = usage error.",
		Example: "  aps doctor\n  aps doctor ../svc --json",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kitDir, workDir := globals(cmd)
			engine, _ := cmd.Flags().GetString(flagEngine)
			if engine != "script" && engine != "go" {
				return sharedkernel.Usage(fmt.Errorf("--%s must be script or go, not %q", flagEngine, engine))
			}
			c := application.DoctorCommand{KitDir: kitDir, WorkDir: workDir, JSON: asJSON, Engine: engine == "go"}
			if len(args) == 1 {
				c.Target = args[0]
			}
			code, err := svc.Doctor(cmd.Context(), c)
			return result(cmd.OutOrStdout(), asJSON, code, err)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable report on stdout")
	// Preview of the Go doctor; hidden until it replaces doctor.sh (docs/adr/0002).
	cmd.Flags().String(flagEngine, "script", "audit with doctor.sh (script) or the Go doctor (go)")
	_ = cmd.Flags().MarkHidden(flagEngine) // only fails for an unknown flag
	return cmd
}

// versionInfo is `aps version --json`.
type versionInfo struct {
	CLI       string `json:"cli"`
	Kit       string `json:"kit,omitempty"`
	KitDir    string `json:"kit_dir,omitempty"`
	KitSource string `json:"kit_source,omitempty"`
	KitError  string `json:"kit_error,omitempty"`
}

// VersionCmd is `aps version`. A missing kit is reported, not an error: the CLI's version is still known.
func VersionCmd(svc *application.Service, cliVersion string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the CLI's version and the version of the kit it would run",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kitDir, _ := globals(cmd)
			v := versionInfo{CLI: cliVersion}
			k, err := svc.Info(kitDir)
			if err != nil {
				if !errors.Is(err, application.ErrNotFound) {
					return sharedkernel.Usage(err)
				}
				v.KitError = err.Error()
			} else {
				v.Kit, v.KitDir, v.KitSource = k.Version, k.Dir, k.Source
			}
			out := cmd.OutOrStdout()
			if asJSON {
				if err := json.NewEncoder(out).Encode(v); err != nil {
					return fmt.Errorf("writing version: %w", err)
				}
				return nil
			}
			text := fmt.Sprintf("aps %s\n", v.CLI)
			if v.KitError != "" {
				text += fmt.Sprintf("kit: not found (%s)\n", v.KitError)
			} else {
				text += fmt.Sprintf("kit %s (%s, found via %s)\n", v.Kit, v.KitDir, v.KitSource)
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
