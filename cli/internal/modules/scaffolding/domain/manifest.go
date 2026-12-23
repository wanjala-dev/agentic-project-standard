package domain

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// SchemaVersion is the manifest schema this engine reads. Every manifest states it ("schema = 1"); the
// engine refuses any other value, so a kit written for a newer engine fails loudly instead of being
// half-understood.
const SchemaVersion = 1

// KitManifestPath is the kit's top-level manifest, relative to the kit directory.
const KitManifestPath = "kit.toml"

// KitManifest is kit.toml: the choices a project is scaffolded with, how they are validated, which
// layers are copied in which order, and the kit-wide rules (ignored files, placeholders that appear in
// many layers, generated files, next steps).
type KitManifest struct {
	Schema     int               `toml:"schema"`
	Ignore     []string          `toml:"ignore"` // never copied from any layer (editor and cache files)
	Dirs       []string          `toml:"dirs"`   // directories every project gets, even when empty
	Options    map[string]Option `toml:"option"`
	Rules      []Rule            `toml:"rule"`
	Prompts    []Prompt          `toml:"prompt"`
	Layers     []LayerRef        `toml:"layer"`
	Excludes   []Exclude         `toml:"exclude"`
	Values     []Value           `toml:"value"`
	Transforms []Transform       `toml:"transform"`
	Generate   []Generate        `toml:"generate"`
	Next       []Next            `toml:"next"`
}

// Option is one choice: its allowed values or pattern, its default, and the error for a bad value.
// ${value} in Error is the rejected value.
type Option struct {
	Values   []string    `toml:"values"`
	Pattern  string      `toml:"pattern"`
	Default  string      `toml:"default"`
	Defaults []CondValue `toml:"defaults"` // conditional defaults; the first that holds wins, then Default
	Error    string      `toml:"error"`
	// Manifest locates the layer that describes each value (a framework, an add-on): a path pattern
	// in which ${value} is the value, e.g. "stacks/*/frameworks/${value}".
	Manifest string `toml:"manifest"`
	// Conflicts are options that can't be given with this one (an --iac project has no language stack);
	// ConflictsError is the message, where ${given} lists the ones given. Sets fixes other answers when
	// this option is chosen.
	Conflicts      []string          `toml:"conflicts"`
	ConflictsError string            `toml:"conflicts_error"`
	Sets           map[string]string `toml:"sets"`
}

// CondValue is a value that applies when its condition holds.
type CondValue struct {
	When  Cond   `toml:"when"`
	Value string `toml:"value"`
}

// Rule rejects a combination of choices. Phase says when the engine checks it (see Phases).
type Rule struct {
	Phase string `toml:"phase"`
	When  Cond   `toml:"when"`
	Error string `toml:"error"`
}

// Phases are the points in resolution where rules run, in order:
//   - project: when a project type (--iac) is chosen, before anything else is defaulted;
//   - framework: after the framework is known (and its language inferred), before other defaults;
//   - choices: after lang, profile, ci and deploy have their defaults and passed their value checks;
//   - addon: for each add-on as it is added (the add-on's own requires), with ${addon} set.
var Phases = []string{"project", "framework", "choices", "addon"}

// Prompt is one question of the interactive mode. Choices, when set, restrict the answer.
type Prompt struct {
	Var         string   `toml:"var"`
	Text        string   `toml:"text"`
	Default     string   `toml:"default"`
	Choices     []string `toml:"choices"`
	When        Cond     `toml:"when"`
	NoneIsEmpty bool     `toml:"none_is_empty"` // the answer "none" means an empty list
	// Redirect sends an answer to another variable instead (answering "opentofu" to the language
	// question chooses --iac opentofu and leaves the language unset).
	Redirect map[string]string `toml:"redirect"`
}

// LayerRef places a layer in the copy order. Path may refer to ${lang}, ${framework}, ${ci} and, with
// Each, the item (${addon} for each add-on, ${agent} for each agent). A layer whose manifest is missing
// is an error, unless Optional: then it is skipped when its directory doesn't exist either.
type LayerRef struct {
	Path     string `toml:"path"`
	Each     string `toml:"each"` // "addons" or "agents": one layer per item, in the list's order
	When     Cond   `toml:"when"`
	Optional bool   `toml:"optional"`
}

// EachItem maps a list variable to the name of its item inside a per-item layer.
var EachItem = map[string]string{"addons": "addon", "agents": "agent"}

// Exclude leaves paths out of every layer's tree when its condition holds.
type Exclude struct {
	Paths []string `toml:"paths"`
	When  Cond     `toml:"when"`
}

// Value defines a named value for ${name} references and conditions. The first definition whose
// condition holds wins; an active layer's [values] table beats kit.toml.
type Value struct {
	Name  string `toml:"name"`
	Value string `toml:"value"`
	When  Cond   `toml:"when"`
	File  string `toml:"file"`  // read the value from this kit file (trimmed) instead
	Strip string `toml:"strip"` // and remove the first occurrence of this text from it
}

// Transform edits files written by this run whose destination path matches Files, when its condition
// holds. Exactly one action is set:
//   - replace + with: replace every occurrence of a literal string (with may use ${name});
//   - regex + with: replace matches of an RE2 expression, line by line (with may use ${1} groups);
//   - drop_lines_containing: remove lines containing a literal string;
//   - drop_lines_matching: remove lines matching an RE2 expression (unless_contains: only when the
//     file doesn't contain that string after the earlier transforms);
//   - set_content: replace the whole file;
//   - json_delete: remove a key (a.b.c) from a JSON file, re-encoded the way jq prints it.
type Transform struct {
	Files          []string `toml:"files"`
	When           Cond     `toml:"when"`
	Replace        string   `toml:"replace"`
	Regex          string   `toml:"regex"`
	With           *string  `toml:"with"`
	DropContaining string   `toml:"drop_lines_containing"`
	DropMatching   string   `toml:"drop_lines_matching"`
	UnlessContains string   `toml:"unless_contains"`
	SetContent     *string  `toml:"set_content"`
	JSONDelete     string   `toml:"json_delete"`

	re *regexp.Regexp
}

// Generate writes a file that has no template, when its condition holds and the path is free. A
// generated file that already exists is left alone and not reported as skipped. Generated files are
// written after every copy, and not at all in a dry run.
type Generate struct {
	Path    string `toml:"path"`
	Content string `toml:"content"`
	When    Cond   `toml:"when"`
}

// Next is one line of the next-steps list printed after scaffolding.
type Next struct {
	Text string `toml:"text"`
	When Cond   `toml:"when"`
}

// LayerManifest is the manifest beside a layer: <layer dir>.toml. It describes the files the layer
// contributes and what to do with them.
type LayerManifest struct {
	Schema      int    `toml:"schema"`
	Description string `toml:"description"`
	// Tree is the directory copied as a whole, relative to the layer directory: "." for the layer
	// directory itself, "files" for its files/ subdirectory, "" for none.
	Tree       string            `toml:"tree"`
	Executable []string          `toml:"executable"` // globs (relative to the tree) written with mode 0755
	Renames    map[string]string `toml:"renames"`    // tree path -> project path, for names go:embed can't carry
	Omit       []string          `toml:"omit"`       // project paths no later layer may write (a framework replacing stack files)
	Lang       string            `toml:"lang"`       // a framework's language
	// SetsFramework makes an add-on an alias of a framework (the django add-on is the django framework).
	SetsFramework string            `toml:"sets_framework"`
	Implies       []Imply           `toml:"implies"`  // add-ons a framework needs
	Requires      []Rule            `toml:"requires"` // checks when this framework or add-on is chosen
	Files         []FileMap         `toml:"files"`    // single files copied to a chosen path
	Values        map[string]string `toml:"values"`
	Transforms    []Transform       `toml:"transform"`
}

// Imply adds an add-on when a framework is chosen.
type Imply struct {
	Addon string `toml:"addon"`
	When  Cond   `toml:"when"`
}

// FileMap copies one file (or every file a glob matches, when Dest ends in "/") to a project path.
type FileMap struct {
	Src  string `toml:"src"`
	Dest string `toml:"dest"`
}

// Kit is a loaded kit: its files, its version and its manifests.
type Kit struct {
	FS       fs.FS
	Version  string
	Manifest KitManifest
	Layers   map[string]*LayerManifest // by layer path (the directory, relative to the kit)
}

// Action names the transform's single action.
func (t *Transform) Action() (string, error) {
	var set []string
	if t.Replace != "" {
		set = append(set, "replace")
	}
	if t.Regex != "" {
		set = append(set, "regex")
	}
	if t.DropContaining != "" {
		set = append(set, "drop_lines_containing")
	}
	if t.DropMatching != "" {
		set = append(set, "drop_lines_matching")
	}
	if t.SetContent != nil {
		set = append(set, "set_content")
	}
	if t.JSONDelete != "" {
		set = append(set, "json_delete")
	}
	if len(set) != 1 {
		return "", fmt.Errorf("a transform needs exactly one action, has %v", set)
	}
	a := set[0]
	if (a == "replace" || a == "regex") != (t.With != nil) {
		return "", errors.New(`"with" goes with replace or regex, and only with them`)
	}
	if t.UnlessContains != "" && a != "drop_lines_matching" {
		return "", errors.New("unless_contains goes only with drop_lines_matching")
	}
	return a, nil
}

func (t *Transform) check(sc Schema) error {
	a, err := t.Action()
	if err != nil {
		return err
	}
	if len(t.Files) == 0 {
		return errors.New("a transform needs files")
	}
	for _, f := range t.Files {
		if err := CheckGlob(f); err != nil {
			return err
		}
	}
	if err := t.When.Check(sc); err != nil {
		return fmt.Errorf("when: %w", err)
	}
	for _, s := range []*string{t.With, t.SetContent} {
		if s != nil {
			if err := CheckRefs(*s, sc); err != nil {
				return err
			}
		}
	}
	switch a {
	case "regex":
		t.re, err = regexp.Compile(t.Regex)
	case "drop_lines_matching":
		t.re, err = regexp.Compile(t.DropMatching)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", a, err)
	}
	return nil
}

// VarSchema returns what conditions and references in this kit may use.
func (k *KitManifest) VarSchema() Schema {
	s := Schema{Strings: map[string]bool{}, Lists: map[string]bool{}, Enums: map[string][]string{}}
	for _, n := range StringVars {
		s.Strings[n] = true
	}
	for _, n := range ListVars {
		s.Lists[n] = true
	}
	for _, n := range EachItem {
		s.Strings[n] = true
	}
	for name, o := range k.Options {
		if len(o.Values) > 0 {
			s.Enums[name] = o.Values
			if o.Default != "" && !contains(o.Values, o.Default) && !strings.Contains(o.Default, "${") {
				s.Enums[name] = append(append([]string{}, o.Values...), o.Default) // "none" for --iac
			}
		}
	}
	if v, ok := s.Enums["addons"]; ok {
		s.Enums["addon"] = v
	}
	if v, ok := s.Enums["agents"]; ok {
		s.Enums["agent"] = v
	}
	for _, v := range k.Values {
		s.Strings[v.Name] = true
	}
	return s
}

// Check validates kit.toml on its own: schema version, option definitions, conditions, references,
// globs and regular expressions.
func (k *KitManifest) Check() error {
	if k.Schema != SchemaVersion {
		return fmt.Errorf("schema = %d, this engine reads schema %d", k.Schema, SchemaVersion)
	}
	for _, name := range RequiredOptions {
		if _, ok := k.Options[name]; !ok {
			return fmt.Errorf("option.%s is missing", name)
		}
	}
	sc := k.VarSchema()
	names := make([]string, 0, len(k.Options))
	for n := range k.Options {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		o := k.Options[n]
		if !sc.Strings[n] && !sc.Lists[n] {
			return fmt.Errorf("option.%s: not an answer the engine knows", n)
		}
		if o.Pattern != "" {
			if _, err := regexp.Compile(o.Pattern); err != nil {
				return fmt.Errorf("option.%s.pattern: %w", n, err)
			}
		}
		for _, d := range o.Defaults {
			if err := d.When.Check(sc); err != nil {
				return fmt.Errorf("option.%s.defaults: %w", n, err)
			}
		}
	}
	for i, r := range k.Rules {
		if !contains(Phases, r.Phase) {
			return fmt.Errorf("rule[%d]: phase %q is not one of %v", i, r.Phase, Phases)
		}
		if err := r.When.Check(sc); err != nil {
			return fmt.Errorf("rule[%d]: %w", i, err)
		}
	}
	for i, p := range k.Prompts {
		if err := p.When.Check(sc); err != nil {
			return fmt.Errorf("prompt[%d] (%s): %w", i, p.Var, err)
		}
		if !contains(PromptVars, p.Var) {
			return fmt.Errorf("prompt[%d]: %q is not an answer a prompt can set", i, p.Var)
		}
		for answer, to := range p.Redirect {
			if !contains(PromptVars, to) || !contains(p.Choices, answer) {
				return fmt.Errorf("prompt[%d]: redirect %s -> %s needs a choice and an answer a prompt can set", i, answer, to)
			}
		}
	}
	for i, l := range k.Layers {
		if l.Each != "" && EachItem[l.Each] == "" {
			return fmt.Errorf("layer[%d] (%s): each = %q, want addons or agents", i, l.Path, l.Each)
		}
		if err := l.When.Check(sc); err != nil {
			return fmt.Errorf("layer[%d] (%s): %w", i, l.Path, err)
		}
	}
	for i, e := range k.Excludes {
		for _, p := range e.Paths {
			if err := CheckGlob(p); err != nil {
				return fmt.Errorf("exclude[%d]: %w", i, err)
			}
		}
		if err := e.When.Check(sc); err != nil {
			return fmt.Errorf("exclude[%d]: %w", i, err)
		}
	}
	for _, p := range k.Ignore {
		if err := CheckGlob(p); err != nil {
			return fmt.Errorf("ignore: %w", err)
		}
	}
	for i, v := range k.Values {
		if err := v.When.Check(sc); err != nil {
			return fmt.Errorf("value[%d] (%s): %w", i, v.Name, err)
		}
		if err := CheckRefs(v.Value, sc); err != nil {
			return fmt.Errorf("value[%d] (%s): %w", i, v.Name, err)
		}
	}
	for i := range k.Transforms {
		if err := k.Transforms[i].check(sc); err != nil {
			return fmt.Errorf("transform[%d]: %w", i, err)
		}
	}
	for i, g := range k.Generate {
		if err := CheckGlob(g.Path); err != nil {
			return fmt.Errorf("generate[%d]: %w", i, err)
		}
		if err := g.When.Check(sc); err != nil {
			return fmt.Errorf("generate[%d]: %w", i, err)
		}
		if err := CheckRefs(g.Content, sc); err != nil {
			return fmt.Errorf("generate[%d]: %w", i, err)
		}
	}
	for i, n := range k.Next {
		if err := n.When.Check(sc); err != nil {
			return fmt.Errorf("next[%d]: %w", i, err)
		}
		if err := CheckRefs(n.Text, sc); err != nil {
			return fmt.Errorf("next[%d]: %w", i, err)
		}
	}
	return nil
}

// Check validates a layer manifest against the kit's schema.
func (l *LayerManifest) Check(sc Schema) error {
	if l.Schema != SchemaVersion {
		return fmt.Errorf("schema = %d, this engine reads schema %d", l.Schema, SchemaVersion)
	}
	if l.Tree != "" && l.Tree != "." && (strings.Contains(l.Tree, "..") || path.IsAbs(l.Tree)) {
		return fmt.Errorf("tree %q must be a subdirectory", l.Tree)
	}
	for _, g := range append(append([]string{}, l.Executable...), l.Omit...) {
		if err := CheckGlob(g); err != nil {
			return err
		}
	}
	for from, to := range l.Renames {
		if err := CheckGlob(from); err != nil {
			return fmt.Errorf("renames: %w", err)
		}
		if err := CheckGlob(to); err != nil {
			return fmt.Errorf("renames: %w", err)
		}
	}
	if l.Lang != "" && !contains(sc.Enums["lang"], l.Lang) {
		return fmt.Errorf("lang %q is not a language of this kit", l.Lang)
	}
	if l.SetsFramework != "" && !contains(sc.Enums["framework"], l.SetsFramework) {
		return fmt.Errorf("sets_framework %q is not a framework of this kit", l.SetsFramework)
	}
	for i, im := range l.Implies {
		if !contains(sc.Enums["addons"], im.Addon) {
			return fmt.Errorf("implies[%d]: %q is not an add-on of this kit", i, im.Addon)
		}
		if err := im.When.Check(sc); err != nil {
			return fmt.Errorf("implies[%d]: %w", i, err)
		}
	}
	for i, r := range l.Requires {
		if err := r.When.Check(sc); err != nil {
			return fmt.Errorf("requires[%d]: %w", i, err)
		}
		if err := CheckRefs(r.Error, sc); err != nil {
			return fmt.Errorf("requires[%d]: %w", i, err)
		}
	}
	for i, f := range l.Files {
		if err := CheckGlob(f.Src); err != nil {
			return fmt.Errorf("files[%d]: %w", i, err)
		}
		if err := CheckGlob(strings.TrimSuffix(f.Dest, "/")); err != nil {
			return fmt.Errorf("files[%d]: %w", i, err)
		}
	}
	for name, v := range l.Values {
		if !sc.Strings[name] {
			return fmt.Errorf("values.%s: declare it in kit.toml first (a [[value]] with its default)", name)
		}
		if err := CheckRefs(v, sc); err != nil {
			return fmt.Errorf("values.%s: %w", name, err)
		}
	}
	for i := range l.Transforms {
		if err := l.Transforms[i].check(sc); err != nil {
			return fmt.Errorf("transform[%d]: %w", i, err)
		}
	}
	return nil
}
