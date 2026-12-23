package infrastructure

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiskRepo(t *testing.T) {
	dir := t.TempDir()
	for p, mode := range map[string]os.FileMode{"a.yml": 0o644, ".hidden.yml": 0o644, "s/x.sh": 0o755, "s/y.sh": 0o600, "z/b/c.txt": 0o644} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0o755); err != nil { // #nosec G301 -- test
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte("hi\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	d := Disk{}
	if !d.IsDir(dir) || d.IsDir(filepath.Join(dir, "a.yml")) {
		t.Error("Disk.IsDir")
	}
	r, abs, err := d.Open(context.Background(), dir)
	if err != nil || abs != dir {
		t.Fatal(abs, err)
	}
	if !r.IsFile("a.yml") || r.IsFile("s") || !r.IsDir("s") || !r.IsExecutable("s/x.sh") || r.IsExecutable("s/y.sh") || r.IsExecutable("nope") ||
		!r.OwnerExec("s/x.sh") || r.OwnerExec("s/y.sh") {
		t.Error("file tests")
	}
	if data, ok := r.Read("a.yml"); !ok || string(data) != "hi\n" {
		t.Error("Read")
	}
	if g := strings.Join(r.Glob("*.yml"), ","); g != "a.yml" {
		t.Errorf("Glob skips dotfiles: %s", g)
	}
	if g := strings.Join(r.Glob(".*.yml"), ","); g != ".hidden.yml" {
		t.Errorf("Glob of a dot pattern: %s", g)
	}
	if g := strings.Join(r.Glob("*/*.sh"), ","); g != "s/x.sh,s/y.sh" {
		t.Errorf("Glob: %s", g)
	}
	var walked []string
	for _, e := range r.Walk("z") {
		walked = append(walked, e.Path)
	}
	if strings.Join(walked, ",") != "z/b,z/b/c.txt" {
		t.Errorf("Walk: %v", walked)
	}
	if r.InGit() {
		t.Skip("temp dir inside a git work tree")
	}
	if r.LsFiles() != nil || r.Tracked("a.yml") {
		t.Error("git outside a repo")
	}
	git := func(args ...string) {
		cmd := exec.CommandContext(context.Background(), "git", args...) // #nosec G204 -- test
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", "a.yml")
	if !r.InGit() || !r.Tracked("a.yml") || r.Tracked("s/x.sh") || strings.Join(r.LsFiles(), ",") != "a.yml" {
		t.Error("git")
	}
}

func TestKits(t *testing.T) {
	k, err := Kits{}.Load("")
	if err != nil || k.Version() == "" {
		t.Fatal(err)
	}
	if _, ok := k.Hook("_lib.sh"); !ok {
		t.Error("embedded hook")
	}
	if _, err := (Kits{}).Load(t.TempDir()); err == nil {
		t.Error("a directory without VERSION")
	}
}
