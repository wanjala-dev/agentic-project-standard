package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// refRe matches a ${name} reference. Names start with a letter, so a regular expression's ${1} group
// reference passes through untouched.
var refRe = regexp.MustCompile(`\$\{([a-z][a-z0-9_]*)\}`)

// Refs returns the names a manifest string refers to.
func Refs(s string) []string {
	var out []string
	for _, m := range refRe.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

// Interpolate replaces each ${name} with its value. escape transforms each value first (nil keeps it
// as is); a regular-expression replacement uses it to protect "$" in values.
func Interpolate(s string, v Vars, escape func(string) string) (string, error) {
	var missing []string
	out := refRe.ReplaceAllStringFunc(s, func(m string) string {
		name := m[2 : len(m)-1]
		val, ok := v.Str[name]
		if !ok {
			if l, isList := v.List[name]; isList {
				val, ok = strings.Join(l, ","), true
			}
		}
		if !ok {
			missing = append(missing, name)
			return m
		}
		if escape != nil {
			return escape(val)
		}
		return val
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("unknown reference ${%s} in %q", missing[0], s)
	}
	return out, nil
}

// CheckRefs reports a reference to a name the schema doesn't know.
func CheckRefs(s string, sc Schema) error {
	for _, r := range Refs(s) {
		if !sc.Strings[r] && !sc.Lists[r] {
			return fmt.Errorf("unknown reference ${%s} in %q", r, s)
		}
	}
	return nil
}
