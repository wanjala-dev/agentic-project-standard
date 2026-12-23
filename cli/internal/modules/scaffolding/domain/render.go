package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// lines splits text into lines without their newlines. A final line without a newline counts as a line.
func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// keepLines keeps the lines for which keep is true, each ending in a newline (as grep -v prints them).
func keepLines(s string, keep func(string) bool) string {
	var b strings.Builder
	for _, l := range lines(s) {
		if keep(l) {
			b.WriteString(l)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// mapLines applies f to each line, keeping the newlines as they were (as sed does).
func mapLines(s string, f func(string) string) string {
	parts := strings.Split(s, "\n")
	last := len(parts) - 1
	for i, l := range parts {
		if i == last && l == "" {
			break // the text ended with a newline: no line after it
		}
		parts[i] = f(l)
	}
	return strings.Join(parts, "\n")
}

func (t *Transform) apply(s string, v Vars) (string, error) {
	re := t.re
	switch {
	case t.Replace != "":
		with, err := Interpolate(*t.With, v, nil)
		if err != nil {
			return "", err
		}
		return strings.ReplaceAll(s, t.Replace, with), nil
	case t.Regex != "":
		if re == nil {
			re = regexp.MustCompile(t.Regex)
		}
		with, err := Interpolate(*t.With, v, func(x string) string { return strings.ReplaceAll(x, "$", "$$") })
		if err != nil {
			return "", err
		}
		return mapLines(s, func(l string) string { return re.ReplaceAllString(l, with) }), nil
	case t.DropContaining != "":
		return keepLines(s, func(l string) bool { return !strings.Contains(l, t.DropContaining) }), nil
	case t.DropMatching != "":
		if t.UnlessContains != "" && strings.Contains(s, t.UnlessContains) {
			return s, nil
		}
		if re == nil {
			re = regexp.MustCompile(t.DropMatching)
		}
		return keepLines(s, func(l string) bool { return !re.MatchString(l) }), nil
	case t.SetContent != nil:
		return Interpolate(*t.SetContent, v, nil)
	case t.JSONDelete != "":
		out, err := JQDelete([]byte(s), strings.Split(t.JSONDelete, "."))
		if err != nil {
			return "", fmt.Errorf("json_delete %s: %w", t.JSONDelete, err)
		}
		return string(out), nil
	}
	return "", errNoAction
}
