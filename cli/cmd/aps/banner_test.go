package main

import (
	"bytes"
	"strings"
	"testing"
)

// runBanner runs aps with the TTY check injected and the given environment.
func runBanner(t *testing.T, terminal bool, vars map[string]string, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(t.Context(), args, env{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, stdoutTerminal: terminal,
		getenv: func(k string) string { return vars[k] },
	})
	if code != 0 {
		t.Fatalf("aps %q: exit %d: %s", args, code, errOut.String())
	}
	return out.String()
}

func TestBannerOnATerminal(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"version"}} {
		out := runBanner(t, true, nil, args...)
		if !strings.Contains(out, bannerArt) || !strings.Contains(out, "aps "+version+" - the agentic-project-standard CLI\n"+tagline) {
			t.Errorf("aps %q on a terminal: no banner:\n%s", args, out)
		}
		if strings.Contains(out, "\x1b[") {
			t.Errorf("aps %q: colour without TERM", args)
		}
	}
	if out := runBanner(t, true, map[string]string{"TERM": "xterm-256color"}); !strings.Contains(out, "\x1b[36m") {
		t.Error("no colour on a colour terminal")
	}
	if out := runBanner(t, true, map[string]string{"TERM": "dumb"}); strings.Contains(out, "\x1b[") {
		t.Error("colour on a dumb terminal")
	}
	if out := runBanner(t, true, nil, "new", "--help"); strings.Contains(out, bannerArt) {
		t.Error("the banner belongs to the root help only")
	}
}

func TestNoBannerForMachines(t *testing.T) {
	cases := []struct {
		name     string
		terminal bool
		vars     map[string]string
		args     []string
	}{
		{"piped", false, nil, nil},
		{"piped --help", false, nil, []string{"--help"}},
		{"piped version", false, nil, []string{"version"}},
		{"--json", true, nil, []string{"version", "--json"}},
		{"CI", true, map[string]string{"CI": "true"}, nil},
		{"NO_COLOR", true, map[string]string{"NO_COLOR": "1"}, []string{"version"}},
		{"APS_NO_BANNER", true, map[string]string{"APS_NO_BANNER": "1"}, []string{"--help"}},
	}
	for _, c := range cases {
		if out := runBanner(t, c.terminal, c.vars, c.args...); strings.Contains(out, "|_|") {
			t.Errorf("%s: banner shown:\n%s", c.name, out)
		}
	}
}

func TestVersionJSONIsUnchangedByTheBanner(t *testing.T) {
	plain := runBanner(t, false, nil, "version", "--json")
	tty := runBanner(t, true, map[string]string{"TERM": "xterm"}, "version", "--json")
	if plain != tty || !strings.HasPrefix(plain, `{"cli":"`+version+`"`) {
		t.Errorf("version --json: piped %q, terminal %q", plain, tty)
	}
}

func TestBannerFits(t *testing.T) {
	lines := strings.Split(strings.TrimRight(bannerArt, "\n"), "\n")
	lines = append(lines, "aps "+version+" - the agentic-project-standard CLI", tagline)
	if len(lines) > 8 {
		t.Errorf("banner is %d lines", len(lines))
	}
	for _, l := range lines {
		if len(l) > 60 {
			t.Errorf("wider than 60 columns: %q", l)
		}
		for _, r := range l {
			if r > 126 || (r < 32 && r != '\t') {
				t.Errorf("not plain ASCII: %q", l)
			}
		}
	}
}
