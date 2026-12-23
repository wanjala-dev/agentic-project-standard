package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
)

// fakeKit makes a kit directory (optionally inside a repository layout) and returns its path.
func fakeKit(t *testing.T, root string) string {
	t.Helper()
	k := filepath.Join(root, filepath.FromSlash(SkillRel))
	if err := os.MkdirAll(filepath.Join(k, "stacks"), 0o750); err != nil {
		t.Fatal(err)
	}
	for f, body := range map[string]string{"VERSION": "1.2.3\n", "kit.toml": "schema = 1\n"} {
		if err := os.WriteFile(filepath.Join(k, f), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return k
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestOverride(t *testing.T) {
	repo := t.TempDir()
	kitDir := fakeKit(t, repo)
	for _, tc := range []struct {
		name     string
		l        Locator
		explicit string
		dir      string
		source   string
		ok       bool
	}{
		{"nothing asked for", Locator{Getenv: env(nil)}, "", "", "", false},
		{"--kit at the repo root", Locator{}, repo, kitDir, "flag", true},
		{"--kit at the kit", Locator{Getenv: env(map[string]string{EnvVar: "/elsewhere"})}, kitDir, kitDir, "flag", true},
		{"$APS_KIT_DIR", Locator{Getenv: env(map[string]string{EnvVar: repo})}, "", kitDir, "env", true},
	} {
		k, ok, err := tc.l.Override(tc.explicit)
		if err != nil || ok != tc.ok || k.Dir != tc.dir || k.Source != tc.source || (ok && k.Version != "1.2.3") {
			t.Errorf("%s: %+v %v %v", tc.name, k, ok, err)
		}
	}
	for _, l := range []Locator{{}, {Getenv: env(map[string]string{EnvVar: t.TempDir()})}} {
		explicit := ""
		if l.Getenv == nil {
			explicit = t.TempDir()
		}
		if _, ok, err := l.Override(explicit); ok || !errors.Is(err, application.ErrNotFound) {
			t.Errorf("not a kit: ok %v err %v", ok, err)
		}
	}
}
