// Package infrastructure holds adapters that implement the workspace module's ports.
package infrastructure

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/workspace/application"
)

// Projects finds scaffolded projects on the filesystem.
type Projects struct{}

// Root implements application.Projects.
func (Projects) Root(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("resolving %q: %w", start, err)
	}
	for {
		if isFile(filepath.Join(dir, "scripts", "check.sh")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", application.ErrNotInProject
		}
		dir = parent
	}
}

// Script implements application.Projects.
func (Projects) Script(root, name string) (string, error) {
	p := filepath.Join(root, "scripts", name)
	if !isFile(p) {
		return "", fmt.Errorf("%s has no scripts/%s: %w", root, name, os.ErrNotExist)
	}
	return p, nil
}

// Offers implements application.Projects.
func (Projects) Offers(script, option string) (bool, error) {
	body, err := os.ReadFile(script) // #nosec G304 -- the project's own script
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", script, err)
	}
	return bytes.Contains(body, []byte(option)), nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
