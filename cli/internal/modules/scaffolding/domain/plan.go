package domain

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Entry is one file the plan writes.
type Entry struct {
	Dest      string      // project path
	Src       string      // kit path ("" for a generated file)
	Layer     string      // the layer it comes from ("" for a generated file)
	Mode      fs.FileMode // 0644 or 0755
	Content   []byte      // a generated file's content
	Generated bool
}

// ActiveLayer is a layer the answers select, with the variables its manifest sees.
type ActiveLayer struct {
	Path     string
	Manifest *LayerManifest
	Vars     Vars
}

type activeTransform struct {
	t    *Transform
	vars Vars
}

// Plan is everything a scaffold will do, decided before anything is written: the files in copy order,
// the existing files it leaves alone, and the edits it makes to the files it writes.
type Plan struct {
	Answers    *Answers
	Vars       Vars // answers, derived values and manifest values
	Layers     []ActiveLayer
	Entries    []Entry  // files to write, in order
	Skipped    []string // project paths that already exist and are left alone
	Deleted    []string // project paths the kit wrote before and the project deleted: left out
	Kept       []string // generated paths that already exist: the project's own, not a skip
	Dirs       []string // directories to create even when empty
	transforms []activeTransform
}

// Exists reports whether a project path is already taken (by anything, even a dangling symlink).
type Exists func(rel string) bool

// Deleted reports whether a missing project path is one the project deleted on purpose (the kit wrote it
// before). nil means none: every missing path is written.
type Deleted func(rel string) bool

// ActiveLayers returns the layers the answers select, in copy order.
func (k *Kit) ActiveLayers(a *Answers) ([]ActiveLayer, error) {
	base := a.Vars(k.Version)
	var out []ActiveLayer
	for _, ref := range k.Manifest.Layers {
		items := []string{""}
		if ref.Each != "" {
			items = base.List[ref.Each]
		}
		for _, item := range items {
			v := base
			if ref.Each != "" {
				v = base.with(EachItem[ref.Each], item)
			}
			ok, err := ref.When.Eval(v)
			if err != nil {
				return nil, fmt.Errorf("layer %s: %w", ref.Path, err)
			}
			if !ok {
				continue
			}
			p, err := Interpolate(ref.Path, v, nil)
			if err != nil {
				return nil, fmt.Errorf("layer %s: %w", ref.Path, err)
			}
			m, found := k.Layers[p]
			if !found {
				if st, err := fs.Stat(k.FS, p); ref.Optional && (err != nil || !st.IsDir()) {
					continue
				}
				return nil, fmt.Errorf("layer %s: %w", p, ErrNotPorted)
			}
			out = append(out, ActiveLayer{Path: p, Manifest: m, Vars: v})
		}
	}
	return out, nil
}

// values computes kit.toml's values for these answers, overridden by the first active layer that sets one.
func (k *Kit) values(base Vars, layers []ActiveLayer) (Vars, error) {
	v := base.with()
	for _, def := range k.Manifest.Values {
		if _, done := v.Str[def.Name]; done {
			continue
		}
		ok, err := def.When.Eval(base)
		if err != nil {
			return v, fmt.Errorf("value %s: %w", def.Name, err)
		}
		if !ok {
			continue
		}
		v.Str[def.Name] = def.Value
		if def.File != "" {
			data, err := fs.ReadFile(k.FS, def.File)
			if err != nil {
				return v, fmt.Errorf("value %s: %w", def.Name, err)
			}
			v.Str[def.Name] = strings.Replace(strings.TrimSpace(string(data)), def.Strip, "", 1)
		}
	}
	set := map[string]bool{}
	for _, l := range layers {
		for name, val := range l.Manifest.Values {
			if !set[name] {
				v.Str[name], set[name] = val, true
			}
		}
	}
	for _, def := range k.Manifest.Values { // values may refer to answers and derived values
		s, err := Interpolate(v.Str[def.Name], base, nil)
		if err != nil {
			return v, fmt.Errorf("value %s: %w", def.Name, err)
		}
		v.Str[def.Name] = s
	}
	return v, nil
}

type planner struct {
	k        *Kit
	plan     *Plan
	exists   Exists
	deleted  Deleted
	copied   map[string]bool
	skipped  map[string]bool
	left     map[string]bool
	omit     []string
	excludes []string
}

func (p *planner) add(e Entry) {
	switch {
	case p.copied[e.Dest]:
		// shadowed by a more specific layer's copy in this run: not a skip
	case p.exists(e.Dest):
		if !p.skipped[e.Dest] {
			p.skipped[e.Dest] = true
			p.plan.Skipped = append(p.plan.Skipped, e.Dest)
		}
	case p.deleted != nil && p.deleted(e.Dest):
		p.leaveOut(e.Dest)
	default:
		p.copied[e.Dest] = true
		p.plan.Entries = append(p.plan.Entries, e)
	}
}

// leaveOut records a path the project deleted, once.
func (p *planner) leaveOut(dest string) {
	if !p.left[dest] {
		p.left[dest] = true
		p.plan.Deleted = append(p.plan.Deleted, dest)
	}
}

func mode(executable []string, rel string) fs.FileMode {
	if MatchAny(executable, rel) {
		return 0o755
	}
	return 0o644
}

func (p *planner) tree(l ActiveLayer) error {
	m := l.Manifest
	if m.Tree == "" {
		return nil
	}
	root := path.Join(l.Path, m.Tree)
	var srcs []string
	err := fs.WalkDir(p.k.FS, root, func(src string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("layer %s: %w", l.Path, err)
		}
		if !d.IsDir() {
			srcs = append(srcs, src)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("copying layer %s: %w", l.Path, err)
	}
	sort.Strings(srcs) // byte order of the whole path, as LC_ALL=C sort: the same on every filesystem
	for _, src := range srcs {
		rel := strings.TrimPrefix(src, root+"/")
		dest := rel
		if to, ok := m.Renames[rel]; ok {
			dest = to
		}
		if MatchAny(p.k.Manifest.Ignore, rel) || MatchAny(p.excludes, dest) || MatchAny(p.omit, dest) {
			continue
		}
		p.add(Entry{Dest: dest, Src: src, Layer: l.Path, Mode: mode(m.Executable, rel)})
	}
	return nil
}

func (p *planner) files(l ActiveLayer) error {
	for _, f := range l.Manifest.Files {
		matches, err := fs.Glob(p.k.FS, path.Join(l.Path, f.Src))
		if err != nil {
			return fmt.Errorf("layer %s: files %s: %w", l.Path, f.Src, err)
		}
		if len(matches) == 0 {
			return fmt.Errorf("layer %s: files %s matches nothing", l.Path, f.Src)
		}
		for _, src := range matches {
			dest := f.Dest
			if strings.HasSuffix(dest, "/") {
				dest += path.Base(src)
			}
			p.add(Entry{Dest: dest, Src: src, Layer: l.Path, Mode: mode(l.Manifest.Executable, strings.TrimPrefix(src, l.Path+"/"))})
		}
	}
	return nil
}

// Plan decides what scaffolding these answers writes. Layers are copied most specific first and the
// first copy of a path wins: every layer's tree in order, then every layer's single files, then the
// generated files (not in a dry run). A path that already exists is never written; it is listed in
// Skipped, once. A missing path the project deleted (deleted says so) isn't written either; it is listed
// in Deleted, once.
func (k *Kit) Plan(a *Answers, exists Exists, deleted Deleted) (*Plan, error) {
	layers, err := k.ActiveLayers(a)
	if err != nil {
		return nil, err
	}
	vars, err := k.values(a.Vars(k.Version), layers)
	if err != nil {
		return nil, err
	}
	plan := &Plan{Answers: a, Vars: vars, Layers: layers}
	p := &planner{k: k, plan: plan, exists: exists, deleted: deleted, copied: map[string]bool{}, skipped: map[string]bool{}, left: map[string]bool{}}
	for _, e := range k.Manifest.Excludes {
		ok, err := e.When.Eval(vars)
		if err != nil {
			return nil, fmt.Errorf("exclude: %w", err)
		}
		if ok {
			p.excludes = append(p.excludes, e.Paths...)
		}
	}
	for _, l := range layers {
		p.omit = append(p.omit, l.Manifest.Omit...)
	}
	for _, l := range layers {
		if err := p.tree(l); err != nil {
			return nil, err
		}
	}
	for _, l := range layers {
		if err := p.files(l); err != nil {
			return nil, err
		}
	}
	for _, l := range layers {
		lv := mergeVars(vars, l.Vars)
		for i := range l.Manifest.Transforms {
			plan.transforms = append(plan.transforms, activeTransform{t: &l.Manifest.Transforms[i], vars: lv})
		}
	}
	for i := range k.Manifest.Transforms {
		plan.transforms = append(plan.transforms, activeTransform{t: &k.Manifest.Transforms[i], vars: vars})
	}
	if a.DryRun {
		return plan, nil
	}
	for _, g := range k.Manifest.Generate {
		ok, err := g.When.Eval(vars)
		if err != nil {
			return nil, fmt.Errorf("generate %s: %w", g.Path, err)
		}
		if !ok || p.copied[g.Path] {
			continue
		}
		if exists(g.Path) {
			plan.Kept = append(plan.Kept, g.Path) // the project's own: left alone, not a skip
			continue
		}
		if deleted != nil && deleted(g.Path) {
			p.leaveOut(g.Path)
			continue
		}
		content, err := Interpolate(g.Content, vars, nil)
		if err != nil {
			return nil, fmt.Errorf("generate %s: %w", g.Path, err)
		}
		p.copied[g.Path] = true
		plan.Entries = append(plan.Entries, Entry{Dest: g.Path, Mode: 0o644, Content: []byte(content), Generated: true})
	}
	plan.Dirs = append(plan.Dirs, k.Manifest.Dirs...)
	return plan, nil
}

// mergeVars adds a layer's item variable (addon, agent) to the plan's variables.
func mergeVars(plan, layer Vars) Vars {
	out := plan.with()
	for _, item := range EachItem {
		if v, ok := layer.Str[item]; ok {
			out.Str[item] = v
		}
	}
	return out
}

// Paths returns every project path the kit has a file for in this plan, whatever happens to it: written,
// skipped, left out or kept. They are the paths the stamp records.
func (p *Plan) Paths() []string {
	out := p.Copied()
	out = append(out, p.Skipped...)
	out = append(out, p.Deleted...)
	return append(out, p.Kept...)
}

// Copied returns the project paths the plan writes, in order.
func (p *Plan) Copied() []string {
	out := make([]string, 0, len(p.Entries))
	for _, e := range p.Entries {
		out = append(out, e.Dest)
	}
	return out
}

// Render applies the plan's transforms to one file's content.
func (p *Plan) Render(dest string, content []byte) ([]byte, error) {
	s := string(content)
	for _, at := range p.transforms {
		if !MatchAny(at.t.Files, dest) {
			continue
		}
		ok, err := at.t.When.Eval(at.vars)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dest, err)
		}
		if !ok {
			continue
		}
		if s, err = at.t.apply(s, at.vars); err != nil {
			return nil, fmt.Errorf("%s: %w", dest, err)
		}
	}
	return []byte(s), nil
}

var errNoAction = errors.New("transform has no action")
