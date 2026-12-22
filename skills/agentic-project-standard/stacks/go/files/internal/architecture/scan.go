// Package architecture enforces the module rules with static analysis (go/parser).
// It imports no application package, so nothing it scans can run code at load time.
package architecture

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Import is one import found in a source file.
type Import struct {
	File string
	Line int
	Path string
}

// ImportsInSource parses Go source text and returns its imports.
func ImportsInSource(filename string, src []byte) ([]Import, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", filename, err)
	}
	out := make([]Import, 0, len(f.Imports))
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("unquoting import in %s: %w", filename, err)
		}
		out = append(out, Import{File: filename, Line: fset.Position(spec.Pos()).Line, Path: path})
	}
	return out, nil
}

// GoFiles lists .go files under dir (recursively), skipping testdata and vendor.
func GoFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", dir, err)
	}
	return files, nil
}

// ModuleName reads the module path from go.mod.
func ModuleName(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod")) //nolint:gosec // reads this repo's own go.mod
	if err != nil {
		return "", fmt.Errorf("reading go.mod: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", os.ErrNotExist
}

// Shared lists directories under internal/modules that are not bounded contexts.
var Shared = map[string]bool{"sharedkernel": true, "sharedplatform": true}

// Modules lists bounded-context directories under internal/modules.
func Modules(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "internal", "modules"))
	if err != nil {
		return nil, fmt.Errorf("listing modules: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !Shared[e.Name()] && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Target splits an import path inside internal/modules into [module, layer...], or nil.
func Target(goModule, importPath string) []string {
	rest, ok := strings.CutPrefix(importPath, goModule+"/internal/modules/")
	if !ok {
		return nil
	}
	return strings.Split(rest, "/")
}

// IsStdlib reports whether an import path is from the standard library (no dot in first element).
func IsStdlib(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}
