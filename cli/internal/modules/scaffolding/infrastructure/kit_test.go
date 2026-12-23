package infrastructure

// Schema tests: the kit's manifests load, validate, and agree with the files beside them.

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	agenticprojectstandard "github.com/wanjala-dev/agentic-project-standard"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/domain"
)

// notPorted lists layer directories the engine has no manifest for yet (none: every layer is described).
// The test fails if a listed one gains a manifest or an unlisted one lacks it.
var notPorted = map[string]bool{}

func kitDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", agenticprojectstandard.KitDir))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func diskKit(t *testing.T) *domain.Kit {
	t.Helper()
	k, err := Kits{}.Load(kitDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEmbeddedKitLoads(t *testing.T) {
	k, err := Kits{}.Load("")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := os.ReadFile(filepath.Join(kitDir(t), "VERSION"))
	if k.Version != strings.TrimSpace(string(v)) || len(k.Layers) < 20 {
		t.Errorf("embedded kit %s with %d layers (VERSION %s)", k.Version, len(k.Layers), v)
	}
	d := diskKit(t)
	if len(d.Layers) != len(k.Layers) {
		t.Errorf("embedded kit has %d layer manifests, the checkout %d", len(k.Layers), len(d.Layers))
	}
}

func TestEveryLayerDirectoryHasAManifest(t *testing.T) {
	k := diskKit(t)
	paths, err := k.Manifest.CandidateLayerPaths()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		st, err := os.Stat(filepath.Join(kitDir(t), filepath.FromSlash(p)))
		isDir := err == nil && st.IsDir()
		_, has := k.Layers[p]
		switch {
		case notPorted[p] && has:
			t.Errorf("%s has a manifest now: remove it from notPorted", p)
		case isDir && !has && !notPorted[p]:
			t.Errorf("%s is a layer directory without %s.toml", p, p)
		}
	}
}

// walkTree lists a layer's tree files (relative to the tree), as the engine sees them.
func walkTree(t *testing.T, k *domain.Kit, p string, m *domain.LayerManifest) []string {
	t.Helper()
	if m.Tree == "" {
		return nil
	}
	root := path.Join(p, m.Tree)
	var out []string
	err := fs.WalkDir(k.FS, root, func(f string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(f, root+"/")
		if !d.IsDir() && !domain.MatchAny(k.Manifest.Ignore, rel) {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func layerPaths(k *domain.Kit) []string {
	out := make([]string, 0, len(k.Layers))
	for p := range k.Layers {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// TestManifestModesMatchTheKit: a manifest's executable globs must say exactly which files git marks
// executable, since embedded files carry no mode.
func TestManifestModesMatchTheKit(t *testing.T) {
	k := diskKit(t)
	dir := kitDir(t)
	for _, p := range layerPaths(k) {
		m := k.Layers[p]
		used := map[string]bool{}
		check := func(kitPath, rel string) {
			st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(kitPath)))
			if err != nil {
				t.Fatal(err)
			}
			want := st.Mode().Perm()&0o100 != 0
			got := domain.MatchAny(m.Executable, rel)
			if got != want {
				t.Errorf("%s: executable in the kit %v, in %s.toml %v", kitPath, want, p, got)
			}
			for _, g := range m.Executable {
				if domain.Match(g, rel) {
					used[g] = true
				}
			}
		}
		for _, rel := range walkTree(t, k, p, m) {
			check(path.Join(p, m.Tree, rel), rel)
		}
		for _, f := range m.Files {
			matches, _ := fs.Glob(k.FS, path.Join(p, f.Src))
			if len(matches) == 0 {
				t.Errorf("%s.toml: files %s matches nothing", p, f.Src)
			}
			for _, src := range matches {
				check(src, strings.TrimPrefix(src, p+"/"))
			}
		}
		for _, g := range m.Executable {
			if !used[g] {
				t.Errorf("%s.toml: executable %q matches no file", p, g)
			}
		}
	}
}

var placeholderRe = regexp.MustCompile(`__[A-Z][A-Z0-9_]+__`)

// TestEveryPlaceholderIsReplaced: every __NAME__ in a layer's files has a transform that replaces it at
// that file's project path.
func TestEveryPlaceholderIsReplaced(t *testing.T) {
	k := diskKit(t)
	var all []domain.Transform
	all = append(all, k.Manifest.Transforms...)
	for _, p := range layerPaths(k) {
		all = append(all, k.Layers[p].Transforms...)
	}
	covered := func(token, dest string) bool {
		for _, tr := range all {
			if tr.Replace == token && domain.MatchAny(tr.Files, dest) {
				return true
			}
		}
		return false
	}
	for _, p := range layerPaths(k) {
		m := k.Layers[p]
		files := map[string]string{} // kit path -> project path
		for _, rel := range walkTree(t, k, p, m) {
			dest := rel
			if to, ok := m.Renames[rel]; ok {
				dest = to
			}
			files[path.Join(p, m.Tree, rel)] = dest
		}
		for _, f := range m.Files {
			matches, _ := fs.Glob(k.FS, path.Join(p, f.Src))
			for _, src := range matches {
				dest := f.Dest
				if strings.HasSuffix(dest, "/") {
					dest += path.Base(src)
				}
				files[src] = dest
			}
		}
		for src, dest := range files {
			data, err := fs.ReadFile(k.FS, src)
			if err != nil {
				t.Fatal(err)
			}
			for _, tok := range placeholderRe.FindAllString(string(data), -1) {
				if !covered(tok, dest) {
					t.Errorf("%s: %s is never replaced at %s", src, tok, dest)
				}
			}
		}
	}
}

// TestPerItemLayersDontOverlap: add-on layers (and agent layers) are copied in the order the user
// listed them, so no two may write the same path, or the order would change the result.
func TestPerItemLayersDontOverlap(t *testing.T) {
	k := diskKit(t)
	for _, ref := range k.Manifest.Layers {
		if ref.Each == "" {
			continue
		}
		owner := map[string]string{}
		for _, p := range layerPaths(k) {
			pattern := strings.NewReplacer("${lang}", "*", "${framework}", "*", "${ci}", "*", "${addon}", "*", "${agent}", "*").Replace(ref.Path)
			if ok, _ := path.Match(pattern, p); !ok {
				continue
			}
			group := strings.Replace(p, path.Base(p), "", 1) // the same parent: one item each
			m := k.Layers[p]
			dests := walkTree(t, k, p, m)
			for _, f := range m.Files {
				dests = append(dests, f.Dest)
			}
			for _, d := range dests {
				if prev, ok := owner[group+d]; ok {
					t.Errorf("%s and %s both write %s", prev, p, d)
				}
				owner[group+d] = p
			}
		}
	}
}

func TestDecodeIsStrict(t *testing.T) {
	fsys := fstest.MapFS{
		"VERSION":  {Data: []byte("1.0.0\n")},
		"kit.toml": {Data: []byte("schema = 1\nbogus = 2\n")},
	}
	if _, err := LoadKit(fsys); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("unknown key: %v", err)
	}
	fsys["kit.toml"] = &fstest.MapFile{Data: []byte("schema = [\n")}
	if _, err := LoadKit(fsys); err == nil || !strings.Contains(err.Error(), "kit.toml:") {
		t.Errorf("syntax error: %v", err)
	}
	delete(fsys, "VERSION")
	if _, err := LoadKit(fsys); err == nil {
		t.Error("no VERSION: want an error")
	}
	fsys["VERSION"] = &fstest.MapFile{Data: []byte("1\n")}
	fsys["kit.toml"] = &fstest.MapFile{Data: []byte("schema = 1\n")}
	if _, err := LoadKit(fsys); err == nil || !strings.Contains(err.Error(), "option.") {
		t.Errorf("no options: %v", err)
	}
}

func TestDiskAndGit(t *testing.T) {
	d, g, ctx := Disk{}, Git{}, context.Background()
	dir := t.TempDir()
	f := filepath.Join(dir, "a", "b", "x.sh")
	if err := d.WriteNew(f, []byte("hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(f); st.Mode().Perm()&0o100 == 0 {
		t.Errorf("mode %v", st.Mode())
	}
	if err := d.WriteNew(f, []byte("again"), 0o644); err == nil {
		t.Error("WriteNew overwrote a file")
	}
	if err := os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if !d.Exists(filepath.Join(dir, "link")) || d.Exists(filepath.Join(dir, "nope")) || !d.IsDir(dir) || d.IsDir(f) {
		t.Error("Exists/IsDir")
	}
	if err := d.WriteNew(filepath.Join(dir, "link"), []byte("x"), 0o644); err == nil {
		t.Error("WriteNew followed a dangling symlink")
	}
	if abs, err := d.Abs("rel"); err != nil || !filepath.IsAbs(abs) {
		t.Errorf("Abs: %s %v", abs, err)
	}
	if err := d.WriteNew(filepath.Join(f, "under-a-file"), nil, 0o644); err == nil {
		t.Error("WriteNew under a file: want an error")
	}
	if _, ok := g.TopLevel(ctx, dir); ok {
		t.Skip("the temp directory is inside a git work tree")
	}
	if err := g.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if top, ok := g.TopLevel(ctx, filepath.Join(dir, "a")); !ok || filepath.Base(top) != filepath.Base(dir) {
		t.Errorf("TopLevel = %q, %v", top, ok)
	}
	if err := g.Init(ctx, filepath.Join(dir, "missing", "deeper")); err == nil {
		t.Error("git init in a missing directory: want an error")
	}
}

func TestDiskReplace(t *testing.T) {
	d, dir := Disk{}, t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "stamp")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := d.Replace(link, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := d.ReadFile(link); string(b) != "new" {
		t.Errorf("replaced: %q", b)
	}
	if b, _ := d.ReadFile(target); string(b) != "keep" {
		t.Errorf("Replace wrote through a symlink: %q", b)
	}
	if st, _ := os.Lstat(link); st.Mode()&fs.ModeSymlink != 0 || st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode())
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 2 {
		t.Errorf("a temporary file was left: %v", ents)
	}
	if _, err := d.ReadFile(filepath.Join(dir, "missing")); err == nil {
		t.Error("ReadFile of a missing file: want an error")
	}
	if err := d.Replace(filepath.Join(dir, "no", "dir"), nil, 0o644); err == nil {
		t.Error("Replace into a missing directory: want an error")
	}
}

func TestGitDeletedSince(t *testing.T) {
	ctx, g := context.Background(), Git{}
	repo := t.TempDir()
	if _, ok := g.TopLevel(ctx, repo); ok {
		t.Skip("the temp directory is inside a git work tree")
	}
	if len(g.DeletedSince(ctx, repo, ".agentic-standard.json")) != 0 {
		t.Error("not a repository: want nothing")
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...) // #nosec G204 -- the test's own arguments
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(rel string) {
		t.Helper()
		p := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	// Before the project was stamped: a deletion that isn't the kit's business.
	write("svc/old.txt")
	run("add", "-A")
	run("commit", "-qm", "1")
	run("rm", "-q", "svc/old.txt")
	run("commit", "-qm", "2")
	if len(g.DeletedSince(ctx, filepath.Join(repo, "svc"), ".agentic-standard.json")) != 0 {
		t.Error("no stamp in history: want nothing")
	}
	// Scaffolded into svc/, then a file deleted and one moved.
	for _, f := range []string{"svc/.agentic-standard.json", "svc/a.txt", "svc/docs/b.md", "svc/c.txt", "other/x.txt"} {
		write(f)
	}
	run("add", "-A")
	run("commit", "-qm", "3")
	run("rm", "-q", "svc/docs/b.md", "other/x.txt")
	run("mv", "svc/c.txt", "svc/d.txt")
	run("commit", "-qm", "4")
	got := g.DeletedSince(ctx, filepath.Join(repo, "svc"), ".agentic-standard.json")
	var names []string
	for n := range got {
		names = append(names, n)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "c.txt,docs/b.md" {
		t.Errorf("deleted since the stamp, relative to the project: %v", names)
	}
}
