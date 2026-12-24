// Package api is the kit module's driving adapter: the `aps new`, `aps doctor` and `aps version`
// commands. It stays thin: parse flags into a typed command, call the use case, map the result to an
// exit code.
package api

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// ScaffoldFlag mirrors one option of the scaffolding engine. A test checks the list against the engine's
// parser, so an option added there and not here (or the reverse) fails.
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

// newOptions is the option reference `aps new --help` prints above cobra's flag list: what each choice
// brings and its default.
const newOptions = `Options:
  --lang      python | typescript | go | rust | ruby | none (default: python; ruby means Rails)
  --iac       opentofu: an infrastructure repo instead of an app (OpenTofu on AWS: live/<env> roots,
              modules/, bootstrap/, policy/). Not combinable with --lang, --framework, --deploy or
              --addons; CI is github or none. No Dockerfile, runtime contract or DDD docs.
  --framework none | django | flask (python) | encore | react (typescript) | rails (ruby): a runnable app
              django brings the postgres and celery add-ons, Valkey (Redis-compatible), gunicorn and Flower;
              encore is Encore v2, self-hosted (never Encore Cloud), with Express and Postgres;
              react is a frontend: a single-page app (Vite) with the same module layout and
              architecture tests, its components as the driving adapter, served by nginx;
              rails is a Rails API on Postgres (Ruby is supported through Rails)
  --addons    comma list: celery, ai (python only), postgres (any); django = --framework django
  --no-ai     django without the ai add-on (pgvector, embeddings, LangGraph, a sample knowledge module)
  --profile   prototype | service | product                 (default: service)
  --ci        github | gitlab | buildkite | none            (default: github)
  --deploy    none | k8s: Kustomize manifests + a local k3d cluster  (default: none)
  --ddd / --no-ddd   strategic DDD docs: glossary, context map, canvas (default: on for product)
  --agents    comma list of agents to write hook config for: claude, codex, cursor, copilot,
              gemini, or "all"                              (default: all)
  --name      project name                                  (default: dir name)
  --module    Go module path                                (default: example.com/<name>)
House preferences (defaults shown; change them to fit your team):
  --ai-attribution none | allowed                           (default: none)
  --python <version>                                        (default: 3.14)
  --line-length <n>                                         (default: python 120, ts/rust 110)
Output:
  --json      print a machine-readable result on stdout (for agents and scripts)
  --dry-run   show what would be copied or skipped; write nothing
  --interactive  ask on stdin even when not a terminal (for scripted answers)
  --restore   also write the kit's files this project deleted. A re-run leaves them out: the stamp
              (.agentic-standard.json) lists every file the kit wrote, and for a project stamped
              before that list existed, git history says what was deleted since
Every language stack gets a Dockerfile and the runtime contract (docs/runbooks/runtime.md).`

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
		Long: "Scaffold a project into dir. It never overwrites: anything already present is listed as\n" +
			"skipped, so you can merge it by hand. With no dir it asks on the terminal. The kit is the one\n" +
			"embedded in aps, unless --kit or $" + "APS_KIT_DIR names a kit directory.\n\n" + newOptions,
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
			"Works on scaffolded repos and on existing repos you want to bring up to standard.\n" +
			"Exit code: 0 = no failures (warnings allowed), 1 = at least one failure, 2 = usage error.",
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
