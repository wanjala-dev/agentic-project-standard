// Package infrastructure holds adapters that implement the kit module's ports.
package infrastructure

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/kit/application"
)

// EnvVar names the environment variable that points at a kit directory.
const EnvVar = "APS_KIT_DIR"

// SkillRel is where the kit lives inside a repository checkout.
const SkillRel = "skills/agentic-project-standard"

// Locator finds a kit directory when one is asked for: the --kit flag, then $APS_KIT_DIR (flag >
// environment > default, the default being the kit embedded in the binary). One that doesn't point at a
// kit is an error, never a silent fallback to another kit.
type Locator struct {
	Getenv func(string) string
}

// Override implements application.Locator.
func (l Locator) Override(explicit string) (application.Kit, bool, error) {
	if explicit != "" {
		k, err := fromExplicit(explicit, "flag", "--kit")
		return k, err == nil, err
	}
	if l.Getenv != nil {
		if v := l.Getenv(EnvVar); v != "" {
			k, err := fromExplicit(v, "env", EnvVar)
			return k, err == nil, err
		}
	}
	return application.Kit{}, false, nil
}

func fromExplicit(dir, source, what string) (application.Kit, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return application.Kit{}, fmt.Errorf("resolving %s %q: %w", what, dir, err)
	}
	for _, d := range []string{abs, filepath.Join(abs, filepath.FromSlash(SkillRel))} {
		if !isKit(d) {
			continue
		}
		v, err := os.ReadFile(filepath.Join(d, "VERSION")) // #nosec G304 -- the kit's own VERSION file
		if err != nil {
			continue
		}
		return application.Kit{Dir: d, Version: strings.TrimSpace(string(v)), Source: source}, nil
	}
	return application.Kit{}, fmt.Errorf("%w: %s %q has no VERSION, kit.toml and stacks/ (nor %s/ with them)",
		application.ErrNotFound, what, dir, SkillRel)
}

func isKit(d string) bool {
	for _, f := range []string{"VERSION", "kit.toml"} {
		st, err := os.Stat(filepath.Join(d, f))
		if err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	st, err := os.Stat(filepath.Join(d, "stacks"))
	return err == nil && st.IsDir()
}
