package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/application"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRootSearchesUpward(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, filepath.Join(root, "scripts", "check.sh"), "")
	deep := filepath.Join(root, "internal", "modules", "x")
	if err := os.MkdirAll(deep, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, start := range []string{root, deep} {
		got, err := Projects{}.Root(start)
		if err != nil || got != root {
			t.Errorf("Root(%s) = (%s, %v), want %s", start, got, err, root)
		}
	}
}

func TestRootNotFound(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A directory named scripts/check.sh is not the gate.
	if err := os.MkdirAll(filepath.Join(dir, "scripts", "check.sh"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := (Projects{}).Root(dir); !errors.Is(err, application.ErrNotInProject) {
		t.Errorf("err = %v, want ErrNotInProject", err)
	}
}

func TestScript(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, filepath.Join(root, "scripts", "new-module.sh"), "")
	if p, err := (Projects{}).Script(root, "new-module.sh"); err != nil || p != filepath.Join(root, "scripts", "new-module.sh") {
		t.Errorf("Script = (%s, %v)", p, err)
	}
	if _, err := (Projects{}).Script(root, "missing.sh"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestOffers(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "new-module.sh")
	write(t, p, "usage: new-module.sh <name> [--domain] [--persistence]\n")
	for opt, want := range map[string]bool{"--persistence": true, "--domain": true, "--other": false} {
		if got, err := (Projects{}).Offers(p, opt); err != nil || got != want {
			t.Errorf("Offers(%s) = (%v, %v), want %v", opt, got, err, want)
		}
	}
	if _, err := (Projects{}).Offers(p+".missing", "--domain"); err == nil {
		t.Error("missing file: want an error")
	}
}
