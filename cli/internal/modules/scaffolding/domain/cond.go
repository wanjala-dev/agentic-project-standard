package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Vars are the values a condition or a ${name} reference can see: the resolved answers (lang,
// framework, ...), derived values (k8s_name, stack_line, ...), manifest values (public_api, ...)
// and, inside a per-item layer, the item (addon, agent). Booleans are "true" or "false".
type Vars struct {
	Str  map[string]string
	List map[string][]string
}

// Cond is a manifest condition, as written in TOML: a table whose keys are AND-ed.
//
//	when = { lang = "python" }                 lang is python
//	when = { framework = ["django", "flask"] } framework is one of them
//	when = { deploy_not = "none" }             deploy is not none (a list: none of them)
//	when = { addons_has = "postgres" }         the addons list contains postgres (a list: all of them)
//	when = { addons_lacks = "ai" }             the addons list doesn't contain ai (a list: none of them)
//	when = { ddd = true }                      a boolean answer
//	when = { any = [ { lang = "none" }, { framework = "encore" } ] }   at least one holds
//
// An empty or missing condition always holds.
type Cond map[string]any

type op int

const (
	opIn op = iota
	opNotIn
	opHas
	opLacks
	opAny
)

type term struct {
	key    string // as written, for messages
	name   string // the variable
	op     op
	values []string
	any    []Cond
}

// Schema is what a condition may refer to: string and list variable names, and the allowed values of
// the enumerated ones (so a typo such as framework = "djanga" fails when the kit loads).
type Schema struct {
	Strings map[string]bool
	Lists   map[string]bool
	Enums   map[string][]string // allowed values, for string and list variables that have a fixed set
}

func (c Cond) terms() ([]term, error) {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]term, 0, len(keys))
	for _, k := range keys {
		v := c[k]
		if k == "any" {
			subs, err := condList(v)
			if err != nil {
				return nil, fmt.Errorf("any: %w", err)
			}
			out = append(out, term{key: k, op: opAny, any: subs})
			continue
		}
		t := term{key: k, name: k, op: opIn}
		for suffix, o := range map[string]op{"_not": opNotIn, "_has": opHas, "_lacks": opLacks} {
			if n, ok := strings.CutSuffix(k, suffix); ok {
				t.name, t.op = n, o
			}
		}
		vals, err := condValues(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		t.values = vals
		out = append(out, t)
	}
	return out, nil
}

func condValues(v any) ([]string, error) {
	switch x := v.(type) {
	case string:
		return []string{x}, nil
	case bool:
		return []string{fmt.Sprint(x)}, nil
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("list items must be strings, got %T", e)
			}
			out = append(out, s)
		}
		if len(out) == 0 {
			return nil, errors.New("empty list")
		}
		return out, nil
	case []string:
		return x, nil
	default:
		return nil, fmt.Errorf("want a string, a boolean or a list of strings, got %T", v)
	}
}

func condList(v any) ([]Cond, error) {
	switch x := v.(type) {
	case []any:
		out := make([]Cond, 0, len(x))
		for _, e := range x {
			m, ok := e.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("want a list of tables, got an item of type %T", e)
			}
			out = append(out, Cond(m))
		}
		return out, nil
	case []map[string]any:
		out := make([]Cond, 0, len(x))
		for _, m := range x {
			out = append(out, Cond(m))
		}
		return out, nil
	case []Cond:
		return x, nil
	default:
		return nil, fmt.Errorf("want a list of tables, got %T", v)
	}
}

// Check validates the condition against a schema: known variables, operators that fit the variable's
// kind, and values from the variable's set.
func (c Cond) Check(s Schema) error {
	terms, err := c.terms()
	if err != nil {
		return err
	}
	for _, t := range terms {
		if t.op == opAny {
			for _, sub := range t.any {
				if err := sub.Check(s); err != nil {
					return err
				}
			}
			continue
		}
		isList := s.Lists[t.name]
		switch {
		case isList && (t.op == opIn || t.op == opNotIn):
			return fmt.Errorf("%s: %s is a list; use %s_has or %s_lacks", t.key, t.name, t.name, t.name)
		case !isList && !s.Strings[t.name]:
			return fmt.Errorf("%s: unknown variable %q", t.key, t.name)
		case !isList && (t.op == opHas || t.op == opLacks):
			return fmt.Errorf("%s: %s is not a list", t.key, t.name)
		}
		if enum, ok := s.Enums[t.name]; ok {
			for _, v := range t.values {
				if !contains(enum, v) && v != "" {
					return fmt.Errorf("%s: %q is not a value of %s (%s)", t.key, v, t.name, strings.Join(enum, ", "))
				}
			}
		}
	}
	return nil
}

// Eval reports whether the condition holds.
func (c Cond) Eval(v Vars) (bool, error) {
	terms, err := c.terms()
	if err != nil {
		return false, err
	}
	for _, t := range terms {
		ok, err := t.eval(v)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

func (t term) eval(v Vars) (bool, error) {
	switch t.op {
	case opAny:
		for _, sub := range t.any {
			ok, err := sub.Eval(v)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case opIn, opNotIn:
		s, ok := v.Str[t.name]
		if !ok {
			return false, fmt.Errorf("condition %s: unknown variable %q", t.key, t.name)
		}
		return contains(t.values, s) == (t.op == opIn), nil
	case opHas, opLacks:
		l, ok := v.List[t.name]
		if !ok {
			return false, fmt.Errorf("condition %s: unknown list %q", t.key, t.name)
		}
		for _, want := range t.values {
			if contains(l, want) != (t.op == opHas) {
				return false, nil
			}
		}
		return true, nil
	}
	return false, fmt.Errorf("condition %s: unknown operator", t.key)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
