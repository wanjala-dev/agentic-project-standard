package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
)

// fakeKit writes a minimal kit at dir and returns dir.
func fakeKit(t *testing.T, dir, version string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "stacks"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"scaffold.sh": "exit 0\n", "doctor.sh": "exit 0\n", "VERSION": version + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func noEnv(string) string { return "" }

func TestLocatePrecedence(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	kitDir := fakeKit(t, filepath.Join(repo, SkillRel), "1.2.3")
	other := fakeKit(t, t.TempDir(), "9.9.9")
	exe := filepath.Join(repo, "cli", "bin", "aps")
	envOther := func(k string) string {
		if k == EnvVar {
			return other
		}
		return ""
	}
	tests := []struct {
		name       string
		loc        Locator
		explicit   string
		wantDir    string
		wantSource string
	}{
		{"flag: kit directory", Locator{Getenv: noEnv}, kitDir, kitDir, "flag"},
		{"flag: repository root", Locator{Getenv: noEnv}, repo, kitDir, "flag"},
		{"flag beats env", Locator{Getenv: envOther}, repo, kitDir, "flag"},
		{"env beats executable", Locator{Getenv: envOther, Executable: exe}, "", other, "env"},
		{"executable inside a checkout", Locator{Getenv: noEnv, Executable: exe}, "", kitDir, "executable"},
		{"nil getenv", Locator{Executable: exe}, "", kitDir, "executable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k, err := tc.loc.Locate(tc.explicit)
			if err != nil {
				t.Fatal(err)
			}
			if k.Dir != tc.wantDir || k.Source != tc.wantSource {
				t.Errorf("Locate = %+v, want dir %s source %s", k, tc.wantDir, tc.wantSource)
			}
		})
	}
}

func TestLocateReadsVersion(t *testing.T) {
	t.Parallel()
	k, err := Locator{}.Locate(fakeKit(t, t.TempDir(), "0.42.0"))
	if err != nil || k.Version != "0.42.0" {
		t.Errorf("Locate = (%+v, %v), want version 0.42.0", k, err)
	}
}

func TestLocateFollowsSymlinkedExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	t.Parallel()
	repo := t.TempDir()
	kitDir := fakeKit(t, filepath.Join(repo, SkillRel), "1.0.0")
	target := filepath.Join(repo, "cli", "aps")
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "aps")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	k, err := Locator{Executable: link}.Locate("")
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(kitDir); k.Dir != want {
		t.Errorf("Dir = %s, want %s", k.Dir, want)
	}
}

func TestLocateNotFound(t *testing.T) {
	t.Parallel()
	notKit := t.TempDir()
	partial := t.TempDir() // VERSION and scripts but no stacks/
	for _, f := range []string{"scaffold.sh", "doctor.sh", "VERSION"} {
		if err := os.WriteFile(filepath.Join(partial, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	envBad := func(k string) string {
		if k == EnvVar {
			return notKit
		}
		return ""
	}
	tests := []struct {
		name     string
		loc      Locator
		explicit string
	}{
		{"flag is not a kit", Locator{Getenv: noEnv}, notKit},
		{"flag lacks stacks/", Locator{Getenv: noEnv}, partial},
		{"env is not a kit, and never falls back", Locator{Getenv: envBad, Executable: filepath.Join(fakeKit(t, t.TempDir(), "1.0.0"), "aps")}, ""},
		{"nothing to go on", Locator{Getenv: noEnv}, ""},
		{"executable outside any checkout", Locator{Getenv: noEnv, Executable: filepath.Join(notKit, "aps")}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := tc.loc.Locate(tc.explicit); !errors.Is(err, application.ErrNotFound) {
				t.Errorf("Locate error = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestLocateRealKit(t *testing.T) {
	t.Parallel()
	// This test runs from cli/internal/modules/kit/infrastructure; the repository root is five levels up.
	k, err := Locator{}.Locate(filepath.Join("..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(k.Dir, "VERSION"))
	if err != nil || k.Version == "" || k.Version+"\n" != string(want) {
		t.Errorf("real kit version %q, VERSION file %q (%v)", k.Version, want, err)
	}
}

func TestOverride(t *testing.T) {
	if _, ok, err := (Locator{Getenv: func(string) string { return "" }}).Override(""); ok || err != nil {
		t.Errorf("nothing asked for: ok %v err %v", ok, err)
	}
	if _, ok, err := (Locator{}).Override(t.TempDir()); ok || err == nil {
		t.Errorf("--kit that isn't a kit: ok %v err %v", ok, err)
	}
	missing := filepath.Join(t.TempDir(), "nope")
	if _, ok, err := (Locator{Getenv: func(string) string { return missing }}).Override(""); ok || err == nil {
		t.Errorf("$APS_KIT_DIR that isn't a kit: ok %v err %v", ok, err)
	}
}
