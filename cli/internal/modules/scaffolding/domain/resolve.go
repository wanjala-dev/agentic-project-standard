package domain

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// ErrNotPorted means a choice is valid for the kit but its layer has no manifest yet, so the engine
// can't scaffold it.
var ErrNotPorted = errors.New("not described by a manifest yet")

// ValueManifest returns the manifest that describes one value of an option (a framework, an add-on),
// found through the option's manifest pattern, and its layer path.
func (k *Kit) ValueManifest(option, value string) (string, *LayerManifest, error) {
	o, ok := k.Manifest.Options[option]
	if !ok || o.Manifest == "" {
		return "", nil, fmt.Errorf("option.%s has no manifest pattern", option)
	}
	pattern := strings.ReplaceAll(o.Manifest, "${value}", value)
	keys := make([]string, 0, len(k.Layers))
	for p := range k.Layers {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		if ok, _ := path.Match(pattern, p); ok {
			return p, k.Layers[p], nil
		}
	}
	return "", nil, fmt.Errorf("--%s %s: %w", option, value, ErrNotPorted)
}

type resolver struct {
	k *Kit
	o Options
	a Answers
}

func (r *resolver) varsNow() Vars { return r.a.Vars(r.k.Version) }

// optionError formats the option's error for a rejected value.
func (r *resolver) optionError(name, value string) error {
	o := r.k.Manifest.Options[name]
	msg := strings.NewReplacer("${value}", value, "${values}", strings.Join(o.Values, ", ")).Replace(o.Error)
	return &UsageError{Msg: msg}
}

// check validates an option's value: one of its values, or matching its pattern.
func (r *resolver) check(name, value string) error {
	o := r.k.Manifest.Options[name]
	if len(o.Values) > 0 && !contains(o.Values, value) {
		return r.optionError(name, value)
	}
	if o.Pattern != "" && !matchPattern(o.Pattern, value) {
		return r.optionError(name, value)
	}
	return nil
}

// orDefault returns v, or the option's default when v is empty.
func (r *resolver) orDefault(name, v string) (string, error) {
	if v != "" {
		return v, nil
	}
	o := r.k.Manifest.Options[name]
	for _, d := range o.Defaults {
		ok, err := d.When.Eval(r.varsNow())
		if err != nil {
			return "", err
		}
		if ok {
			return d.Value, nil
		}
	}
	return Interpolate(o.Default, r.varsNow(), nil)
}

// rules runs kit.toml's rules for a phase, then the extra ones (a framework's or add-on's requires).
func (r *resolver) rules(phase string, extra []Rule, kv ...string) error {
	v := r.varsNow().with(kv...)
	var all []Rule
	for _, rule := range r.k.Manifest.Rules {
		if rule.Phase == phase {
			all = append(all, rule)
		}
	}
	all = append(all, extra...)
	for _, rule := range all {
		ok, err := rule.When.Eval(v)
		if err != nil {
			return err
		}
		if ok {
			msg, err := Interpolate(rule.Error, v, nil)
			if err != nil {
				return err
			}
			return &UsageError{Msg: msg}
		}
	}
	return nil
}

// Resolve turns raw options into validated answers, in scaffold.sh's order, so the first error a user
// sees is the same. target resolves the target directory: the path to report (absolute when it exists or
// will be created, else as given) and the name it gives a project (the directory's own name when it
// exists, else the last element as given). Nothing is written.
func Resolve(k *Kit, o Options, target func(string) (resolved, base string)) (*Answers, error) {
	r := &resolver{k: k, o: o}
	a := &r.a
	a.Lang, a.Framework, a.NoAI, a.DryRun, a.Restore, a.JSON = o.Lang, o.Framework, o.NoAI, o.DryRun, o.Restore, o.JSON
	a.Addons, a.Agents, a.IAC, a.CI = []string{}, []string{}, "none", o.CI
	ddd := o.DDD

	// a project type of its own (--iac): its value, the app options it refuses, its rules, what it fixes
	if o.IAC != "" {
		opt := k.Manifest.Options["iac"]
		a.IAC = o.IAC
		if err := r.check("iac", o.IAC); err != nil {
			return nil, err
		}
		var given []string
		for _, g := range o.Given {
			if contains(opt.Conflicts, g) {
				given = append(given, g)
			}
		}
		if len(given) > 0 {
			msg, err := Interpolate(opt.ConflictsError, r.varsNow().with("given", strings.Join(given, " ")), nil)
			if err != nil {
				return nil, err
			}
			return nil, &UsageError{Msg: msg}
		}
		if err := r.rules("project", nil); err != nil {
			return nil, err
		}
		for name, v := range opt.Sets {
			switch name {
			case "lang":
				a.Lang = v
			case "framework":
				a.Framework = v
			case "deploy":
				o.Deploy = v
			case "ddd":
				ddd = v
			default:
				return nil, fmt.Errorf("option.iac.sets: %s can't be set", name)
			}
		}
	}

	// framework, and the language it implies
	var err error
	if a.Framework, err = r.orDefault("framework", a.Framework); err != nil {
		return nil, err
	}
	if err := r.check("framework", a.Framework); err != nil {
		return nil, err
	}
	if err := r.rules("framework", nil); err != nil {
		return nil, err
	}
	if a.Framework != "none" {
		_, fw, err := k.ValueManifest("framework", a.Framework)
		if err != nil {
			return nil, err
		}
		if err := r.rules("", fw.Requires); err != nil {
			return nil, err
		}
		a.Lang = fw.Lang
	}

	// the other choices
	for _, f := range []struct {
		name string
		dst  *string
		src  string
	}{{"lang", &a.Lang, a.Lang}, {"profile", &a.Profile, o.Profile}, {"ci", &a.CI, o.CI}, {"deploy", &a.Deploy, o.Deploy}} {
		if *f.dst, err = r.orDefault(f.name, f.src); err != nil {
			return nil, err
		}
	}
	agents, err := r.orDefault("agents", o.Agents)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"lang", "profile", "ci", "deploy"} {
		v := map[string]string{"lang": a.Lang, "profile": a.Profile, "ci": a.CI, "deploy": a.Deploy}[name]
		if err := r.check(name, v); err != nil {
			return nil, err
		}
		if name == "deploy" {
			if err := r.rules("choices", nil); err != nil {
				return nil, err
			}
		}
	}
	if a.AIAttribution, err = r.orDefault("ai_attribution", o.AIAttribution); err != nil {
		return nil, err
	}
	if a.Python, err = r.orDefault("python", o.Python); err != nil {
		return nil, err
	}
	a.LineLength = o.LineLength
	for _, c := range []struct{ name, v string }{{"ai_attribution", a.AIAttribution}, {"python", a.Python}} {
		if err := r.check(c.name, c.v); err != nil {
			return nil, err
		}
	}
	if a.LineLength != "" {
		if err := r.check("line_length", a.LineLength); err != nil {
			return nil, err
		}
	}
	switch ddd {
	case "":
		a.DDD = a.Profile == "product"
	default:
		a.DDD = ddd == "true"
	}

	// target and name
	var base string
	a.Target, base = target(o.Target)
	a.Name = o.Name
	if a.Name == "" {
		a.Name = base
	}
	if err := r.check("name", a.Name); err != nil {
		return nil, err
	}
	if a.Module, err = r.orDefault("module", o.Module); err != nil {
		return nil, err
	}

	// add-ons: the user's, in order (each validated as it is added), then the framework's
	for _, x := range SplitList(o.Addons) {
		if contains(a.Addons, x) {
			continue // listed twice: once is enough
		}
		if !contains(k.Manifest.Options["addons"].Values, x) {
			return nil, r.optionError("addons", x)
		}
		_, am, err := k.ValueManifest("addons", x)
		if err != nil {
			return nil, err
		}
		if am.SetsFramework != "" {
			if err := r.rules("", am.Requires, "addon", x); err != nil {
				return nil, err
			}
			a.Framework = am.SetsFramework
			a.Addons = append(a.Addons, x)
			continue
		}
		if err := r.rules("addon", am.Requires, "addon", x); err != nil {
			return nil, err
		}
		a.Addons = append(a.Addons, x)
	}
	if a.Framework != "none" {
		_, fw, err := k.ValueManifest("framework", a.Framework)
		if err != nil {
			return nil, err
		}
		for _, im := range fw.Implies {
			ok, err := im.When.Eval(r.varsNow())
			if err != nil {
				return nil, err
			}
			if ok && !contains(a.Addons, im.Addon) {
				a.Addons = append(a.Addons, im.Addon)
				if _, am, err := k.ValueManifest("addons", im.Addon); err == nil && am.SetsFramework == "" {
					a.Implied = append(a.Implied, im.Addon)
				} else if err != nil {
					return nil, err
				}
			}
		}
	}

	// agents
	if agents == "all" {
		agents = strings.Join(k.Manifest.Options["agents"].Values, ",")
	}
	for _, x := range SplitList(agents) {
		if err := r.check("agents", x); err != nil {
			return nil, err
		}
		if !contains(a.Agents, x) {
			a.Agents = append(a.Agents, x)
		}
	}
	return a, nil
}
