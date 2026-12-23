package process

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.sh")
	// No executable bit on purpose: the runner invokes bash explicitly.
	if err := os.WriteFile(p, []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunPassesArgsEnvDirStdinAndExitCode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := script(t, `printf '%s|' "$@"; echo "$APS_T"; pwd; cat; echo err >&2; exit 3`)
	var out, errOut bytes.Buffer
	r := &Runner{Stdin: strings.NewReader("in\n"), Stdout: &out, Stderr: &errOut}
	code, err := r.Run(t.Context(), sharedkernel.Invocation{Script: s, Args: []string{"a b", "--c"}, Dir: dir, Env: []string{"APS_T=v"}})
	if err != nil {
		t.Fatal(err)
	}
	if code != 3 {
		t.Errorf("exit code = %d, want 3", code)
	}
	realDir, _ := filepath.EvalSymlinks(dir)
	want := "a b|--c|v\n" + realDir + "\nin\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if errOut.String() != "err\n" {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func TestRunExitCodes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"success", "exit 0", 0},
		{"failure", "exit 1", 1},
		{"usage", "exit 2", 2},
		{"high", "exit 125", 125},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, err := (&Runner{}).Run(t.Context(), sharedkernel.Invocation{Script: script(t, tc.body)})
			if err != nil || code != tc.want {
				t.Errorf("Run = (%d, %v), want (%d, nil)", code, err, tc.want)
			}
		})
	}
}

func TestRunReportsSignalAs128PlusSignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX signals")
	}
	t.Parallel()
	code, err := (&Runner{}).Run(t.Context(), sharedkernel.Invocation{Script: script(t, "kill -KILL $$")})
	if err != nil || code != 128+9 {
		t.Errorf("Run = (%d, %v), want (137, nil)", code, err)
	}
}

func TestOutputCapturesStdout(t *testing.T) {
	t.Parallel()
	var errOut bytes.Buffer
	out, code, err := (&Runner{Stderr: &errOut}).Output(t.Context(), sharedkernel.Invocation{Script: script(t, "echo one two; echo e >&2; exit 4")})
	if err != nil || code != 4 || out != "one two\n" || errOut.String() != "e\n" {
		t.Errorf("Output = (%q, %d, %v), stderr %q", out, code, err, errOut.String())
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()
	if _, err := (&Runner{}).Run(t.Context(), sharedkernel.Invocation{Script: filepath.Join(t.TempDir(), "missing.sh")}); err == nil {
		t.Error("missing script: want an error")
	}
	s := script(t, "exit 0")
	if _, err := (&Runner{Bash: "no-such-bash-for-aps-tests"}).Run(t.Context(), sharedkernel.Invocation{Script: s}); err == nil {
		t.Error("missing bash: want an error")
	}
	if _, err := (&Runner{}).Run(t.Context(), sharedkernel.Invocation{Script: s, Dir: filepath.Join(t.TempDir(), "nope")}); err == nil {
		t.Error("missing working directory: want an error")
	}
}
