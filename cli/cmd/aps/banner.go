package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// bannerArt is the owl and "aps" in plain ASCII (no box-drawing, no emoji), so it renders in any terminal.
const bannerArt = `  ,_,        __ _  _ __   ___
 (O,O)      / _' || '_ \ / __|
 (   )     | (_| || |_) |\__ \
 -"-"-      \__,_|| .__/ |___/
                  |_|
`

// tagline is the one line under the art.
const tagline = "Scaffold, audit and check projects to the standard."

// showBanner decides whether a human is watching: stdout is a terminal, and nothing asked for plain
// output (CI, NO_COLOR, APS_NO_BANNER). Scripts, pipes, CI and --json never see it.
func showBanner(e env) bool {
	if !e.stdoutTerminal {
		return false
	}
	for _, v := range []string{"CI", "NO_COLOR", "APS_NO_BANNER"} {
		if e.getenv(v) != "" {
			return false
		}
	}
	return true
}

// writeBanner prints the art, the version and the tagline. Colour only on a terminal that has it (NO_COLOR
// already turned the whole banner off).
func writeBanner(w io.Writer, e env, version string) {
	art := bannerArt
	if term := e.getenv("TERM"); term != "" && term != "dumb" {
		art = "\x1b[36m" + art + "\x1b[0m"
	}
	_, _ = fmt.Fprintf(w, "%saps %s - the agentic-project-standard CLI\n%s\n\n", art, version, tagline) // decoration: a failed write is not an error
}

// addBanner shows the banner above the root help (bare `aps` and `aps --help`) and above `aps version`'s
// text output (never with --json).
func addBanner(root *cobra.Command, e env, version string) {
	if !showBanner(e) {
		return
	}
	help := root.HelpFunc()
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		if c == root {
			writeBanner(c.OutOrStdout(), e, version)
		}
		help(c, args)
	})
	for _, c := range root.Commands() {
		if c.Name() != "version" || c.RunE == nil {
			continue
		}
		run := c.RunE
		c.RunE = func(cmd *cobra.Command, args []string) error {
			if asJSON, _ := cmd.Flags().GetBool("json"); !asJSON {
				writeBanner(cmd.OutOrStdout(), e, version)
			}
			return run(cmd, args)
		}
	}
}
