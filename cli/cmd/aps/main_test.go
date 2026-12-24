package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fixture is a fake project whose scripts echo their arguments and exit with $APS_EXIT. aps new and aps
// doctor run the real engine and doctor with the kit embedded in the binary; APS_KIT_DIR is unset.
type fixture struct{ project string }

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{project: t.TempDir()}
	echo := "printf '%s\\n' \"$(basename \"$0\") $*\"; exit \"${APS_EXIT:-0}\"\n"
	for _, p := range []string{filepath.Join(f.project, "scripts", "check.sh"), filepath.Join(f.project, "scripts", "new-module.sh")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(echo), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f fixture) run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(t.Context(), args, env{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, getenv: func(string) string { return "" },
	})
	return code, out.String(), errOut.String()
}

func TestCommandsReachTheirTargets(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-C", f.project, "check", "lint"}, "check.sh lint\n"},
		{[]string{"-C", filepath.Join(f.project, "scripts"), "add", "module", "orders"}, "new-module.sh orders\n"},
		{[]string{"new", "--version"}, ""}, // aps new has no --version flag: usage error below
	} {
		code, out, errOut := f.run(t, tc.args...)
		if tc.want == "" {
			if code != 2 {
				t.Errorf("aps %q = %d, want 2", tc.args, code)
			}
			continue
		}
		if code != 0 || out != tc.want {
			t.Errorf("aps %q = (%d, %q, %q), want (0, %q)", tc.args, code, out, errOut, tc.want)
		}
	}
	dir := t.TempDir()
	code, out, _ := f.run(t, "-C", dir, "new", "--lang", "go", "--json", "--dry-run", "svc")
	if code != 0 || !strings.Contains(out, `"go.mod"`) || !strings.Contains(out, `"dry_run": true`) {
		t.Errorf("aps new: %d %s", code, out)
	}
	code, out, _ = f.run(t, "-C", dir, "new", "--lang", "none", "--name", "leg-name", "leg")
	if code != 0 || !strings.Contains(out, "Scaffolded 'leg-name' (none,") {
		t.Errorf("aps new: %d %s", code, out)
	}
	code, out, _ = f.run(t, "-C", dir, "doctor", "--json", "leg")
	if code != 1 || !strings.Contains(out, `"scaffolded": true`) {
		t.Errorf("aps doctor: %d %s", code, out)
	}
	if code, out, _ := f.run(t, "doctor", "-h"); code != 0 || !strings.Contains(out, "Exit code: 0 = no failures") {
		t.Errorf("aps doctor -h: %d %s", code, out)
	}
	if code, out, _ := f.run(t, "new", "--help"); code != 0 || !strings.Contains(out, "--framework none | django | flask (python)") || !strings.Contains(out, "(default: service)") {
		t.Errorf("aps new --help prints the option reference: %d %s", code, out)
	}
	if code, _, errOut := f.run(t, "-C", dir, "new", "--lang", "cobol", "x"); code != 1 || !strings.Contains(errOut, "unknown --lang 'cobol'") {
		t.Errorf("a rejected scaffold: %d %q", code, errOut)
	}
	for _, gone := range []string{"__scaffold", "__doctor"} { // the commands scaffold.sh and doctor.sh ran
		if code, _, _ := f.run(t, gone); code != 2 {
			t.Errorf("aps %s: exit %d, want a usage error", gone, code)
		}
	}
}

func TestScriptExitCodesPassThrough(t *testing.T) {
	f := newFixture(t)
	for _, want := range []string{"1", "2", "42"} {
		t.Setenv("APS_EXIT", want)
		for _, args := range [][]string{{"-C", f.project, "check"}, {"-C", f.project, "add", "module", "m"}} {
			code, _, errOut := f.run(t, args...)
			if got := strconv.Itoa(code); got != want || errOut != "" {
				t.Errorf("aps %q: exit %s stderr %q, want %s and nothing from aps", args, got, errOut, want)
			}
		}
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	f := newFixture(t)
	for _, args := range [][]string{
		{"nope"},
		{"new", "--no-such-flag"},
		{"doctor", "a", "b"},
		{"--kit", t.TempDir(), "doctor"}, // not a kit
		{"-C", t.TempDir(), "check"},     // not a project
	} {
		code, _, errOut := f.run(t, args...)
		if code != 2 || !strings.HasPrefix(errOut, "aps: ") {
			t.Errorf("aps %q = (%d, %q), want exit 2 with an aps: message", args, code, errOut)
		}
	}
}

func TestVersionAndHelp(t *testing.T) {
	f := newFixture(t)
	if code, out, _ := f.run(t, "version"); code != 0 || out != "aps "+version+"\nkit "+version+" (embedded)\n" {
		t.Errorf("version = (%d, %q)", code, out)
	}
	if code, out, _ := f.run(t, "--version"); code != 0 || !strings.Contains(out, version) {
		t.Errorf("--version = (%d, %q)", code, out)
	}
	if code, out, _ := f.run(t); code != 0 || !strings.Contains(out, "Available Commands") {
		t.Errorf("no args = (%d, %q), want help", code, out)
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		if code, out, _ := f.run(t, "completion", shell); code != 0 || len(out) < 100 {
			t.Errorf("completion %s = (%d, %d bytes)", shell, code, len(out))
		}
	}
}

// TestVersionMatchesKit: the CLI is released with the kit, so its version must equal VERSION.
func TestVersionMatchesKit(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "skills", "agentic-project-standard", "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got != version {
		t.Errorf("main.version = %s, kit VERSION = %s: bump them together", version, got)
	}
}
