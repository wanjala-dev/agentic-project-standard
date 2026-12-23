package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fixture is a fake kit and a fake project whose scripts echo their arguments and exit with $APS_EXIT.
type fixture struct{ kit, project string }

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{kit: t.TempDir(), project: t.TempDir()}
	echo := "printf '%s\\n' \"$(basename \"$0\") $*\"; exit \"${APS_EXIT:-0}\"\n"
	files := map[string]string{
		filepath.Join(f.kit, "scaffold.sh"):                  echo,
		filepath.Join(f.kit, "doctor.sh"):                    echo,
		filepath.Join(f.kit, "VERSION"):                      "7.7.7\n",
		filepath.Join(f.project, "scripts", "check.sh"):      echo,
		filepath.Join(f.project, "scripts", "new-module.sh"): echo,
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(f.kit, "stacks"), 0o750); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(t.Context(), args, env{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut,
		getenv: func(k string) string {
			if k == "APS_KIT_DIR" {
				return f.kit
			}
			return ""
		},
	})
	return code, out.String(), errOut.String()
}

func TestCommandsReachTheirScripts(t *testing.T) {
	f := newFixture(t)
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"new", "svc", "--lang", "go"}, "scaffold.sh --lang go svc\n"},
		{[]string{"doctor", "--json"}, "doctor.sh --json\n"},
		{[]string{"-C", f.project, "check", "lint"}, "check.sh lint\n"},
		{[]string{"-C", filepath.Join(f.project, "scripts"), "add", "module", "orders"}, "new-module.sh orders\n"},
	}
	for _, tc := range tests {
		code, out, errOut := f.run(t, tc.args...)
		if code != 0 || out != tc.want {
			t.Errorf("aps %q = (%d, %q, %q), want (0, %q)", tc.args, code, out, errOut, tc.want)
		}
	}
}

func TestScriptExitCodesPassThrough(t *testing.T) {
	f := newFixture(t)
	for _, want := range []string{"1", "2", "42"} {
		t.Setenv("APS_EXIT", want)
		for _, args := range [][]string{{"new", "x"}, {"doctor"}, {"-C", f.project, "check"}, {"-C", f.project, "add", "module", "m"}} {
			code, _, errOut := f.run(t, args...)
			if got := strconv.Itoa(code); got != want || errOut != "" {
				t.Errorf("aps %q: exit %d stderr %q, want %s and nothing from aps", args, code, errOut, want)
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
	if code, out, _ := f.run(t, "version"); code != 0 || out != "aps "+version+"\nkit 7.7.7 ("+f.kit+", found via env)\n" {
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

// TestNewWithTheEngine runs the Go engine end to end with the kit embedded in the binary.
func TestNewWithTheEngine(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	code := run(t.Context(), []string{"-C", dir, "new", "--engine", "go", "--lang", "python", "--json", "--dry-run", "svc"}, env{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, getenv: func(string) string { return "" },
	})
	if code != 0 || !strings.Contains(out.String(), `"dry_run": true`) || !strings.Contains(out.String(), `"pyproject.toml"`) {
		t.Errorf("aps new --engine go: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = run(t.Context(), []string{"new", "--engine", "rust", "svc"}, env{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, getenv: func(string) string { return "" },
	})
	if code != 2 || !strings.Contains(errOut.String(), "--engine must be script or go") {
		t.Errorf("--engine rust: exit %d %q", code, errOut.String())
	}
	if code := run(t.Context(), []string{"new", "--engine", "go", "--lang", "go", filepath.Join(dir, "g")}, env{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, getenv: func(string) string { return "" },
	}); code != 0 {
		t.Errorf("--engine go --lang go: exit %d %q", code, errOut.String())
	}
}

// TestDoctorWithTheEngine runs the Go doctor end to end with the embedded kit.
func TestDoctorWithTheEngine(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	e := env{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, getenv: func(string) string { return "" }}
	if code := run(t.Context(), []string{"-C", dir, "doctor", "--engine", "go", "--json"}, e); code != 1 || !strings.Contains(out.String(), `"scaffolded": false`) {
		t.Errorf("aps doctor --engine go: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	if code := run(t.Context(), []string{"doctor", "--engine", "bash"}, e); code != 2 {
		t.Errorf("--engine bash: exit %d", code)
	}
}
