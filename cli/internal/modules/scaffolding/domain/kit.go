package domain

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// layerVars maps the variables a layer path may use to the option whose values they take.
var layerVars = map[string]string{
	"lang": "lang", "iac": "iac", "framework": "framework", "ci": "ci", "addon": "addons", "agent": "agents",
}

// CandidateLayerPaths expands every layer path in kit.toml over the values of the options it refers to:
// the paths at which a layer manifest may exist.
func (k *KitManifest) CandidateLayerPaths() ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, l := range k.Layers {
		paths := []string{l.Path}
		for _, ref := range Refs(l.Path) {
			opt, ok := layerVars[ref]
			if !ok {
				return nil, fmt.Errorf("layer %s: ${%s} can't be used in a layer path (use lang, iac, framework, ci, addon, agent)", l.Path, ref)
			}
			var next []string
			for _, p := range paths {
				for _, v := range k.Options[opt].Values {
					next = append(next, strings.ReplaceAll(p, "${"+ref+"}", v))
				}
			}
			paths = next
		}
		for _, p := range paths {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// DeriveValues gives an option that has a manifest pattern and no values the values whose manifests
// exist: every stacks/python/addons/<name>.toml makes <name> an add-on. They are sorted.
func (k *Kit) DeriveValues() error {
	for name, o := range k.Manifest.Options {
		if len(o.Values) > 0 || o.Manifest == "" {
			continue
		}
		pattern := strings.ReplaceAll(o.Manifest, "${value}", "*") + ".toml"
		matches, err := fs.Glob(k.FS, pattern)
		if err != nil {
			return fmt.Errorf("option.%s.manifest: %w", name, err)
		}
		for _, m := range matches {
			o.Values = append(o.Values, strings.TrimSuffix(path.Base(m), ".toml"))
		}
		if len(o.Values) == 0 {
			return fmt.Errorf("option.%s: no manifest matches %s", name, pattern)
		}
		sort.Strings(o.Values)
		k.Manifest.Options[name] = o
	}
	return nil
}

// Check validates every layer manifest against the kit's schema, and that what they name exists.
func (k *Kit) Check() error {
	if err := k.Manifest.Check(); err != nil {
		return fmt.Errorf("%s: %w", KitManifestPath, err)
	}
	sc := k.Manifest.VarSchema()
	for _, v := range k.Manifest.Values {
		if v.File == "" {
			continue
		}
		if _, err := fs.Stat(k.FS, v.File); err != nil {
			return fmt.Errorf("%s: value %s: file %s is not in the kit", KitManifestPath, v.Name, v.File)
		}
	}
	paths := make([]string, 0, len(k.Layers))
	for p := range k.Layers {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		m := k.Layers[p]
		if err := m.Check(sc); err != nil {
			return fmt.Errorf("%s.toml: %w", p, err)
		}
		if m.Tree != "" {
			if st, err := fs.Stat(k.FS, path.Join(p, m.Tree)); err != nil || !st.IsDir() {
				return fmt.Errorf("%s.toml: tree %q is not a directory of the kit", p, m.Tree)
			}
		}
	}
	return nil
}
