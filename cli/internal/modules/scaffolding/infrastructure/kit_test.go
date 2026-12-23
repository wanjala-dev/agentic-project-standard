package infrastructure

// Schema tests: the kit's manifests load, validate, and agree with the files beside them.

import (
	"bufio"
	"context"
	"io/fs"
	"os"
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

// notPorted lists the layer directories the engine has no manifest for yet. Each later change that
// ports one removes it here; the test fails if a listed one gains a manifest or an unlisted one lacks it.
var notPorted = map[string]bool{
	"stacks/go": true, "stacks/rust": true, "stacks/ruby": true, "stacks/typescript": true,
	"stacks/ruby/frameworks/rails": true, "stacks/typescript/frameworks/encore": true,
	"stacks/iac-opentofu": true, "ci/github/iac-opentofu": true,
	"starter/deploy-k8s-encore": true, "starter/deploy-k8s-rails": true,
	"ci/github/go": true, "ci/github/rust": true, "ci/github/ruby": true, "ci/github/typescript": true,
	"ci/gitlab/go": true, "ci/gitlab/rust": true, "ci/gitlab/ruby": true, "ci/gitlab/typescript": true, "ci/gitlab/typescript-encore": true,
	"ci/buildkite/go": true, "ci/buildkite/rust": true, "ci/buildkite/ruby": true, "ci/buildkite/typescript": true, "ci/buildkite/typescript-encore": true,
}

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

// TestOmitMatchesTheOmitFile keeps a framework's omit list and scaffold.sh's omit file in step while
// both exist.
func TestOmitMatchesTheOmitFile(t *testing.T) {
	k := diskKit(t)
	for _, p := range layerPaths(k) {
		data, err := os.ReadFile(filepath.Join(kitDir(t), filepath.FromSlash(p), "omit"))
		if err != nil {
			if len(k.Layers[p].Omit) > 0 {
				t.Errorf("%s.toml omits files but %s/omit doesn't exist", p, p)
			}
			continue
		}
		var lines []string
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			if l := sc.Text(); l != "" {
				lines = append(lines, l)
			}
		}
		if strings.Join(lines, ",") != strings.Join(k.Layers[p].Omit, ",") {
			t.Errorf("%s: omit file %v, manifest %v", p, lines, k.Layers[p].Omit)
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
