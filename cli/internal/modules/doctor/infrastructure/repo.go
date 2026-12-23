// Package infrastructure holds doctor's adapters: the repository on disk (with git), and the kit
// (embedded in the binary, or a kit directory).
package infrastructure

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	agenticprojectstandard "github.com/wanjala-dev/agentic-project-standard"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/doctor/domain"
)

// Disk opens repositories on disk.
type Disk struct{}

// IsDir reports whether dir is a directory.
func (Disk) IsDir(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}

// Open returns the repository at dir and its absolute path.
func (Disk) Open(ctx context.Context, dir string) (domain.Repo, string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, "", fmt.Errorf("resolving %s: %w", dir, err)
	}
	return &repo{ctx: ctx, root: abs}, abs, nil
}

type repo struct {
	ctx  context.Context //nolint:containedctx // one read-only audit: git calls share its context
	root string
}

func (r *repo) abs(rel string) string { return filepath.Join(r.root, filepath.FromSlash(rel)) }

func (r *repo) IsFile(rel string) bool {
	st, err := os.Stat(r.abs(rel))
	return err == nil && st.Mode().IsRegular()
}

func (r *repo) IsDir(rel string) bool {
	st, err := os.Stat(r.abs(rel))
	return err == nil && st.IsDir()
}

func (r *repo) IsExecutable(rel string) bool {
	if _, err := os.Stat(r.abs(rel)); err != nil {
		return false
	}
	return executable(r.abs(rel))
}

func (r *repo) OwnerExec(rel string) bool {
	st, err := os.Lstat(r.abs(rel))
	return err == nil && st.Mode().Perm()&0o100 != 0
}

func (r *repo) Read(rel string) ([]byte, bool) {
	data, err := os.ReadFile(r.abs(rel)) // #nosec G304 -- doctor reads the repository it was asked to audit
	return data, err == nil
}

// Glob matches like a shell: "*" and "?" don't match a leading "." unless the pattern does; matches are
// sorted in byte order.
func (r *repo) Glob(pattern string) []string {
	parts := strings.Split(pattern, "/")
	cur := []string{""}
	for _, seg := range parts {
		var next []string
		for _, dir := range cur {
			entries, err := os.ReadDir(r.abs(dir))
			if err != nil {
				continue
			}
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, ".") && !strings.HasPrefix(seg, ".") {
					continue
				}
				if ok, _ := path.Match(seg, name); ok {
					next = append(next, path.Join(dir, name))
				}
			}
		}
		cur = next
	}
	sort.Strings(cur)
	return cur
}

func (r *repo) Walk(rel string) []domain.Entry {
	var out []domain.Entry
	root := r.abs(rel)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil //nolint:nilerr // an unreadable entry is skipped, as find and grep -r do
		}
		sub, _ := filepath.Rel(r.root, p)
		out = append(out, domain.Entry{Path: filepath.ToSlash(sub), IsDir: d.IsDir()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (r *repo) git(args ...string) ([]byte, bool) {
	cmd := exec.CommandContext(r.ctx, "git", args...) // #nosec G204 -- fixed git subcommands
	cmd.Dir = r.root
	var out bytes.Buffer
	cmd.Stdout = &out
	ok := cmd.Run() == nil
	return out.Bytes(), ok
}

func (r *repo) InGit() bool {
	_, ok := r.git("rev-parse", "--git-dir")
	return ok
}

func (r *repo) Tracked(rel string) bool {
	_, ok := r.git("ls-files", "--error-unmatch", rel)
	return ok
}

func (r *repo) LsFiles() []string {
	out, ok := r.git("ls-files")
	if !ok || len(out) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

// Kits loads the kit doctor compares against.
type Kits struct{}

type kit struct {
	fsys    fs.FS
	version string
}

func (k kit) Version() string { return k.version }

func (k kit) Hook(name string) ([]byte, bool) {
	data, err := fs.ReadFile(k.fsys, "starter/common/.claude/hooks/"+name)
	return data, err == nil
}

// Load implements application.Kits; dir "" is the embedded kit.
func (Kits) Load(dir string) (domain.Kit, error) {
	fsys := agenticprojectstandard.Kit()
	if dir != "" {
		fsys = os.DirFS(dir)
	}
	v, err := fs.ReadFile(fsys, "VERSION")
	if err != nil {
		return nil, fmt.Errorf("reading the kit's VERSION: %w", err)
	}
	return kit{fsys: fsys, version: strings.TrimSpace(string(v))}, nil
}
