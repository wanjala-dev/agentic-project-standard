package agenticprojectstandard

import (
	"io/fs"
	"testing"
)

func TestKitIsEmbedded(t *testing.T) {
	k := Kit()
	for _, f := range []string{"VERSION", "kit.toml", "starter/common/.claude/settings.json", "stacks/python/frameworks/_wsgi/files/config/gunicorn.py"} {
		if _, err := fs.Stat(k, f); err != nil {
			t.Errorf("embedded kit is missing %s: %v", f, err)
		}
	}
}
