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
