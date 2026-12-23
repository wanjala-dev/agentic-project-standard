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

// SkillRel is where the kit lives inside a repository checkout or a release archive.
const SkillRel = "skills/agentic-project-standard"

// Locator finds the kit on the filesystem. Precedence follows the usual flag > environment > default
// order: the --kit flag, then $APS_KIT_DIR, then the directories above the running executable (a binary
// built in a checkout, or unpacked from an archive that ships the kit beside it). An explicit flag or
// variable that doesn't point at a kit is an error, never a silent fallback to another kit.
type Locator struct {
	Getenv     func(string) string
	Executable string // path of the running binary; "" skips the executable lookup
}

// Locate implements application.Locator.
func (l Locator) Locate(explicit string) (application.Kit, error) {
	if explicit != "" {
		return fromExplicit(explicit, "flag", "--kit")
	}
	if l.Getenv != nil {
		if v := l.Getenv(EnvVar); v != "" {
			return fromExplicit(v, "env", EnvVar)
		}
	}
	if l.Executable != "" {
		exe := l.Executable
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		for dir := filepath.Dir(exe); ; {
			if k, ok := probe(dir); ok {
				k.Source = "executable"
				return k, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return application.Kit{}, fmt.Errorf("%w: pass --kit <dir> or set %s to a checkout of agentic-project-standard (the repository root or %s)",
		application.ErrNotFound, EnvVar, SkillRel)
}

// Override implements application.OverrideLocator: the --kit flag, then $APS_KIT_DIR; ok is false when
// neither is set.
func (l Locator) Override(explicit string) (application.Kit, bool, error) {
	if explicit == "" && (l.Getenv == nil || l.Getenv(EnvVar) == "") {
		return application.Kit{}, false, nil
	}
	k, err := l.Locate(explicit)
	return k, err == nil, err
}

func fromExplicit(dir, source, what string) (application.Kit, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return application.Kit{}, fmt.Errorf("resolving %s %q: %w", what, dir, err)
	}
	k, ok := probe(abs)
	if !ok {
		return application.Kit{}, fmt.Errorf("%w: %s %q has no scaffold.sh, doctor.sh, VERSION and stacks/ (nor %s/ with them)",
			application.ErrNotFound, what, dir, SkillRel)
	}
	k.Source = source
	return k, nil
}

// probe accepts dir if it is the kit directory, or a repository root with the kit at SkillRel.
func probe(dir string) (application.Kit, bool) {
	for _, d := range []string{dir, filepath.Join(dir, filepath.FromSlash(SkillRel))} {
		if !isKit(d) {
			continue
		}
		v, err := os.ReadFile(filepath.Join(d, "VERSION")) // #nosec G304 -- the kit's own VERSION file
		if err != nil {
			continue
		}
		return application.Kit{Dir: d, Version: strings.TrimSpace(string(v))}, true
	}
	return application.Kit{}, false
}

func isKit(d string) bool {
	for _, f := range []string{"scaffold.sh", "doctor.sh", "VERSION"} {
		st, err := os.Stat(filepath.Join(d, f))
		if err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	st, err := os.Stat(filepath.Join(d, "stacks"))
	return err == nil && st.IsDir()
}
