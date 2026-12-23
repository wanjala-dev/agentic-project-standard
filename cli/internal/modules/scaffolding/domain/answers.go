// Package domain is the scaffolding engine's core: the manifest model (kit.toml and the layer manifests),
// conditions, globs and ${name} references, resolving choices into answers, planning which files a
// project gets, and rendering them. It is pure: no filesystem, no processes.
package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// StringVars are the string (and boolean) variables conditions and ${name} references may use, besides
// kit.toml's values and the per-item variables (addon, agent).
var StringVars = []string{
	// answers
	"lang", "iac", "framework", "profile", "ci", "deploy", "ai_attribution", "python", "line_length",
	"name", "module", "ddd", "no_ai",
	// derived
	"k8s_name", "ruby_app", "stack_line", "python_nodot", "kit_version",
}

// ListVars are the list variables.
var ListVars = []string{"addons", "agents"}

// RequiredOptions must be defined in kit.toml: the engine validates and defaults each of them.
var RequiredOptions = []string{
	"lang", "iac", "framework", "addons", "profile", "ci", "deploy", "agents", "ai_attribution", "python",
	"line_length", "name", "module",
}

// PromptVars are the answers an interactive prompt can set.
var PromptVars = []string{"target", "lang", "iac", "framework", "addons", "profile", "ci", "deploy", "name", "module"}

// Options are the raw choices as given on the command line (or by prompts): "" means not given.
type Options struct {
	Target        string
	Lang          string
	IAC           string // an infrastructure project type instead of an app ("" = none)
	Framework     string
	Addons        string // comma list as typed
	NoAI          bool
	Profile       string
	CI            string
	Deploy        string
	DDD           string // "", "true" or "false"
	Agents        string // comma list as typed, or "all"
	Name          string
	Module        string
	AIAttribution string
	Python        string
	LineLength    string
	JSON          bool
	DryRun        bool
	Restore       bool // also write the kit files the project deleted
	Interactive   bool
	ShowVersion   bool
	ShowHelp      bool
	Given         []string // the options given, in order (an --iac project refuses the app options)
}

// Answers are the resolved, validated choices a project is scaffolded with.
type Answers struct {
	Target        string // as resolved: absolute once the directory exists, else as given
	Lang          string
	IAC           string // "none" for an app
	Framework     string
	Addons        []string // the user's add-ons in their order, then the ones the framework implies
	Implied       []string // the add-ons the framework added (shown in the report)
	NoAI          bool
	Profile       string
	CI            string
	Deploy        string
	DDD           bool
	Agents        []string
	Name          string
	Module        string
	AIAttribution string
	Python        string
	LineLength    string
	DryRun        bool
	Restore       bool
	JSON          bool
}

// K8sName is the project name made DNS-1123 safe for images, Kubernetes objects and the k3d cluster:
// '.' and '_' become '-', at most 30 characters, no trailing '-'.
func K8sName(name string) string {
	s := strings.NewReplacer(".", "-", "_", "-").Replace(name)
	if len(s) > 30 {
		s = s[:30]
	}
	return strings.TrimRight(s, "-")
}

// RubyApp is the project name as a Ruby constant for the Rails application: my-api.v2 -> MyApiV2, and
// "App" in front when it wouldn't start with a capital letter (9lives -> App9lives).
func RubyApp(name string) string {
	var b strings.Builder
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '.' || r == '_' }) {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	s := b.String()
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		s = "App" + s
	}
	return s
}

// StackLine is the stack as AGENTS.md and the report show it: lang[/framework][ + add-ons], leaving out
// the django add-on (it is the django framework).
func (a *Answers) StackLine() string {
	if a.IAC != "" && a.IAC != "none" {
		return "iac/" + a.IAC + " on AWS"
	}
	s := a.Lang
	if a.Framework != "none" {
		s += "/" + a.Framework
	}
	var shown []string
	for _, x := range a.Addons {
		if x != "django" {
			shown = append(shown, x)
		}
	}
	if len(shown) > 0 {
		s += " + " + strings.Join(shown, ", ")
	}
	return s
}

// Vars returns the answers and derived values as condition and reference variables.
func (a *Answers) Vars(kitVersion string) Vars {
	return Vars{
		Str: map[string]string{
			"lang": a.Lang, "iac": a.IAC, "framework": a.Framework, "profile": a.Profile, "ci": a.CI, "deploy": a.Deploy,
			"ai_attribution": a.AIAttribution, "python": a.Python, "line_length": a.LineLength,
			"name": a.Name, "module": a.Module, "ddd": fmt.Sprint(a.DDD), "no_ai": fmt.Sprint(a.NoAI),
			"k8s_name": K8sName(a.Name), "ruby_app": RubyApp(a.Name), "stack_line": a.StackLine(),
			"python_nodot": strings.ReplaceAll(a.Python, ".", ""), "kit_version": kitVersion,
		},
		List: map[string][]string{"addons": a.Addons, "agents": a.Agents},
	}
}

// with returns a copy of v with extra string variables.
func (v Vars) with(kv ...string) Vars {
	out := Vars{Str: make(map[string]string, len(v.Str)+len(kv)/2), List: v.List}
	for k, x := range v.Str {
		out.Str[k] = x
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out.Str[kv[i]] = kv[i+1]
	}
	return out
}

// UsageError is a rejected command line or choice. The message is what the user sees after "error: ".
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usagef(format string, a ...any) error { return &UsageError{Msg: fmt.Sprintf(format, a...)} }

// ParseArgs reads scaffold.sh's command line: options and one target directory, or the legacy form
// "<dir> <python|common> [name]".
func ParseArgs(args []string) (Options, error) {
	var o Options
	if len(args) >= 2 && !strings.HasPrefix(args[0], "-") && (args[1] == "python" || args[1] == "common") {
		o.Target, o.Lang = args[0], args[1]
		if o.Lang == "common" {
			o.Lang = "none"
		}
		if len(args) >= 3 {
			o.Name = args[2]
		}
		return o, nil
	}
	str, flags := optionMaps(&o)
	for rest := args; len(rest) > 0; {
		a := rest[0]
		rest = rest[1:]
		if _, ok := str[a]; ok || flags[a] != nil || a == "--ddd" || a == "--no-ddd" {
			o.Given = append(o.Given, a)
		}
		if p, ok := str[a]; ok {
			if len(rest) == 0 {
				return o, usagef("option %s needs a value", a)
			}
			*p, rest = rest[0], rest[1:]
			continue
		}
		if p, ok := flags[a]; ok {
			*p = true
			if o.ShowVersion || o.ShowHelp {
				return o, nil // scaffold.sh prints and exits as soon as it sees these
			}
			continue
		}
		switch {
		case a == "--ddd":
			o.DDD = "true"
		case a == "--no-ddd":
			o.DDD = "false"
		case strings.HasPrefix(a, "-"):
			return o, usagef("unknown option %s", a)
		case o.Target != "":
			return o, usagef("more than one target dir")
		default:
			o.Target = a
		}
	}
	return o, nil
}

// optionMaps returns the command line's value options and switches, bound to o's fields.
func optionMaps(o *Options) (map[string]*string, map[string]*bool) {
	str := map[string]*string{
		"--lang": &o.Lang, "--iac": &o.IAC, "--framework": &o.Framework, "--addons": &o.Addons, "--profile": &o.Profile,
		"--ci": &o.CI, "--deploy": &o.Deploy, "--agents": &o.Agents, "--name": &o.Name, "--module": &o.Module,
		"--ai-attribution": &o.AIAttribution, "--python": &o.Python, "--line-length": &o.LineLength,
	}
	flags := map[string]*bool{
		"--no-ai": &o.NoAI, "--json": &o.JSON, "--dry-run": &o.DryRun, "--restore": &o.Restore, "--interactive": &o.Interactive,
		"--version": &o.ShowVersion, "-h": &o.ShowHelp, "--help": &o.ShowHelp,
	}
	return str, flags
}

// OptionNames lists every option the command line takes (scaffold.sh's and aps new's), sorted.
func OptionNames() []string {
	var o Options
	str, flags := optionMaps(&o)
	names := []string{"--ddd", "--no-ddd"}
	for n := range str {
		names = append(names, n)
	}
	for n := range flags {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// SplitList splits a comma list as scaffold.sh does: spaces removed, empty items dropped.
func SplitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		x = strings.ReplaceAll(x, " ", "")
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func matchPattern(pattern, s string) bool {
	re, err := regexp.Compile(pattern)
	return err == nil && re.MatchString(s)
}
