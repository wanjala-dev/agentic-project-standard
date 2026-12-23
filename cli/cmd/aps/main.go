// Command aps is the command-line tool for the agentic-project-standard kit. It scaffolds projects (aps
// new) and audits repositories (aps doctor) from the kit embedded in it, and runs a project's own scripts
// (aps check: scripts/check.sh; aps add module: scripts/new-module.sh). The kit's scaffold.sh and
// doctor.sh are launchers for aps.
//
// This file is the composition root: it builds the adapters, wires each module's commands under one
// root command, and turns the result into the process exit code.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	agenticprojectstandard "github.com/wanjala-dev/agentic-project-standard"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/sharedplatform/process"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// version is released together with the kit, so it equals the kit's VERSION file (the self-test checks
// this). It is a variable only so a release build can stamp it with -ldflags "-X main.version=...";
// nothing assigns it at run time.
var version = "0.16.0"

// env is the process environment main hands to run, so tests can supply their own.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	getenv         func(string) string
	stdinTerminal  bool   // interactive prompts only on a terminal
	stdoutTerminal bool   // the banner only on a terminal
	revision       string // VCS revision of this build, recorded in a project's stamp
}

// isTerminal reports whether f is a character device (a terminal), without a dependency.
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// embeddedVersion is the VERSION of the kit embedded in this binary.
func embeddedVersion() string {
	v, err := fs.ReadFile(agenticprojectstandard.Kit(), "VERSION")
	if err != nil { // the embed is checked at build time; this can't happen in a built binary
		return "unknown"
	}
	return strings.TrimSpace(string(v))
}

// buildRevision is the VCS revision Go stamped into this binary ("" when built without VCS info).
func buildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev != "" && dirty {
		rev += "-dirty"
	}
	return rev
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], env{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv,
		stdinTerminal: isTerminal(os.Stdin), stdoutTerminal: isTerminal(os.Stdout), revision: buildRevision(),
	}))
}

// run executes one command line (without the program name) and returns the process exit code.
func run(ctx context.Context, args []string, e env) int {
	root := newRoot(e)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	var exit *sharedkernel.ExitError
	if errors.As(err, &exit) {
		if exit.Err != nil {
			_, _ = fmt.Fprintf(e.stderr, "aps: %v\n", exit.Err) // nowhere left to report a failed write
		}
		return exit.Code
	}
	// Anything cobra rejects itself (unknown command or flag, wrong number of arguments) is a usage error.
	_, _ = fmt.Fprintf(e.stderr, "aps: %v\nRun 'aps --help' for usage.\n", err)
	return sharedkernel.ExitUsage
}

func newRoot(e env) *cobra.Command {
	root := &cobra.Command{
		Use:   "aps",
		Short: "Scaffold, audit and check projects built to the agentic-project-standard",
		Long: "aps scaffolds projects (aps new) and audits repositories (aps doctor) from the\n" +
			"agentic-project-standard kit embedded in it; the kit's scaffold.sh and doctor.sh run the same\n" +
			"code. In a project it runs scripts/check.sh (aps check) and scripts/new-module.sh (aps add\n" +
			"module) and returns their exit codes. Usage errors exit 2.\n\n" +
			"--kit or $" + kit.EnvVar + " uses a kit directory instead of the embedded kit (kit development).",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetIn(e.stdin)
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	root.PersistentFlags().String(sharedkernel.FlagKit, "", "kit directory or repository checkout (default: $"+kit.EnvVar+", then the kit embedded in aps)")
	root.PersistentFlags().StringP(sharedkernel.FlagDir, "C", "", "run as if aps was started in this directory")

	runner := &process.Runner{Stdin: e.stdin, Stdout: e.stdout, Stderr: e.stderr}
	engine := scaffolding.New(scaffolding.Config{
		Stdin: e.stdin, Stdout: e.stdout, Stderr: e.stderr, StdinTerminal: e.stdinTerminal, Revision: e.revision,
	})
	root.AddCommand(kit.Commands(kit.Config{
		Getenv: e.getenv, CLIVersion: version, EmbeddedVersion: embeddedVersion(), Engine: engine,
		Doctor: doctor.New(doctor.Config{Stdout: e.stdout, Stderr: e.stderr}),
	})...)
	root.AddCommand(workspace.Commands(workspace.Config{Runner: runner, Getenv: e.getenv})...)
	addBanner(root, e, version)
	return root
}
