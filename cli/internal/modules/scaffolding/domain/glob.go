package domain

import (
	"fmt"
	"path"
	"strings"
)

// Match reports whether a slash-separated relative path matches a glob. A "**" segment matches zero or
// more whole segments; every other segment is matched with path.Match (*, ?, [...] within a segment).
//
//	scripts/*.sh           scripts/check.sh, not scripts/x/y.sh
//	**/tests/architecture/**   tests/architecture/a.py and x/tests/architecture/b/c.py
//	deploy/**/*.yaml       deploy/a.yaml and deploy/k8s/base/a.yaml
func Match(pattern, name string) bool {
	return matchSegs(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegs(p, n []string) bool {
	for len(p) > 0 {
		if p[0] == "**" {
			rest := p[1:]
			if len(rest) == 0 {
				return len(n) > 0 // "a/**" needs something under a/
			}
			for i := 0; i <= len(n); i++ {
				if matchSegs(rest, n[i:]) {
					return true
				}
			}
			return false
		}
		if len(n) == 0 {
			return false
		}
		if ok, err := path.Match(p[0], n[0]); err != nil || !ok {
			return false
		}
		p, n = p[1:], n[1:]
	}
	return len(n) == 0
}

// CheckGlob reports a malformed pattern.
func CheckGlob(pattern string) error {
	if pattern == "" || strings.HasPrefix(pattern, "/") || strings.Contains(pattern, "..") {
		return fmt.Errorf("glob %q: must be a non-empty relative path with no .. element", pattern)
	}
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "**" {
			continue
		}
		if strings.Contains(seg, "**") {
			return fmt.Errorf("glob %q: ** must be a whole path segment", pattern)
		}
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("glob %q: %w", pattern, err)
		}
	}
	return nil
}

// MatchAny reports whether name matches one of the patterns.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Match(p, name) {
			return true
		}
	}
	return false
}
