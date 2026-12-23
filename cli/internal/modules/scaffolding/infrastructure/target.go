package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Disk is the project's filesystem.
type Disk struct{}

// Exists reports whether anything (a file, a directory, even a dangling symlink) is at path.
func (Disk) Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// IsDir reports whether path is a directory (following symlinks).
func (Disk) IsDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// Abs returns an absolute, cleaned path.
func (Disk) Abs(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", path, err)
	}
	return abs, nil
}

// MkdirAll creates a directory and its parents.
func (Disk) MkdirAll(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil { // #nosec G301 -- project directories, as mkdir -p makes them
		return fmt.Errorf("creating %s: %w", path, err)
	}
	return nil
}

// WriteNew creates a file that must not exist yet (O_EXCL: never overwrites, never follows a symlink
// planted at the path), with its parent directories.
func (d Disk) WriteNew(path string, data []byte, mode fs.FileMode) error {
	if err := d.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) // #nosec G304 -- the project path the user asked for
	if err != nil {
		return fmt.Errorf("creating %s: %w", path, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close() // the write error is the one to report
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// ReadFile reads a file.
func (Disk) ReadFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the project path the user asked for
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return data, nil
}

// Replace writes path atomically: a temporary file beside it, renamed over it. A symlink at path is
// replaced, never written through.
func (d Disk) Replace(path string, data []byte, mode fs.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".aps-*")
	if err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }() // gone after the rename; cleans up after a failure
	if _, err := f.Write(data); err != nil {
		_ = f.Close() // the write error is the one to report
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	return nil
}

// Git runs the git command.
type Git struct{}

// TopLevel returns the work tree dir is inside, if any. A worktree's .git is a file and a subdirectory of
// a repository has none, so this asks git rather than looking for .git.
func (Git) TopLevel(ctx context.Context, dir string) (string, bool) {
	if out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output(); err != nil || strings.TrimSpace(string(out)) != "true" { // #nosec G204 -- fixed git arguments
		return "", false
	}
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output() // #nosec G204 -- fixed git arguments
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// Init creates a repository on main.
func (Git) Init(ctx context.Context, dir string) error {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput() // #nosec G204 -- fixed git arguments
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("git init: %s", strings.TrimSpace(string(out)))
		}
		return fmt.Errorf("git init: %w", err)
	}
	return nil
}

// DeletedSince returns the paths, relative to dir, deleted in dir after the commit that first added rel
// (renames count as deletions: a file moved away was removed from its old path on purpose). Without git,
// commits, or rel in history, it returns an empty set.
func (Git) DeletedSince(ctx context.Context, dir, rel string) map[string]bool {
	out := map[string]bool{}
	added, err := exec.CommandContext(ctx, "git", "-C", dir, "log", "--diff-filter=A", "--format=%H", "--reverse", "--", rel).Output() // #nosec G204 -- fixed git arguments
	if err != nil {
		return out
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(added)), "\n")
	if first == "" {
		return out
	}
	names, err := exec.CommandContext(ctx, "git", "-C", dir, "log", "--no-renames", "--diff-filter=D", "--name-only", "-z", "--format=", "--relative", first+"..HEAD").Output() // #nosec G204 -- fixed git arguments and a commit id git printed
	if err != nil {
		return out
	}
	for _, n := range strings.Split(string(names), "\x00") {
		if n = strings.TrimSpace(n); n != "" {
			out[n] = true
		}
	}
	return out
}
