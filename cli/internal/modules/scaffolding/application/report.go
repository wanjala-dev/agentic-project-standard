package application

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/domain"
)

// StampPath is the version stamp: what the project was scaffolded from, so doctor can report drift and a
// future upgrade can regenerate the old version for a three-way merge.
const StampPath = ".agentic-standard.json"

// StampSchema is the stamp's schema. Schema 1 (scaffold.sh up to v0.10.0) has no "schema" key and only
// the top-level choices; schema 2 adds the remaining answers and the template the project came from;
// schema 3 adds "files", every project path the kit has a file for (written, or already there), so a
// re-run can tell a file the project deleted from one the kit added since. A re-run adds "files" to an
// older stamp, keeping the rest of it as it is.
const StampSchema = 3

// Report is what a scaffold did, in the shape --json prints.
type Report struct {
	Plan       *domain.Plan
	KitVersion string
	Copied     []string
	Git        string
	Next       []string
	Stamped    bool
	Warnings   []string
}

// jstr escapes a string for the report: backslash, quote and control characters.
func jstr(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '"':
			b.WriteString(`\"`)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// jarr formats a list as the report does: ["a", "b"].
func jarr(items []string) string {
	q := make([]string, len(items))
	for i, x := range items {
		q[i] = `"` + jstr(x) + `"`
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// WriteJSON prints the report as one line of JSON. The shape is a contract: agents and scripts parse it.
func (r *Report) WriteJSON(w io.Writer) error {
	a := r.Plan.Answers
	_, err := fmt.Fprintf(w, `{"name": "%s", "version": "%s", "target": "%s", "lang": "%s", "framework": "%s", "iac": "%s", "addons": %s, "profile": "%s", "ci": "%s", "deploy": "%s", "ddd": %t, "agents": %s, "dry_run": %t, "git": "%s", "copied": %s, "skipped": %s, "deleted": %s, "warnings": %s, "next": %s}`+"\n",
		jstr(a.Name), jstr(r.KitVersion), jstr(a.Target), a.Lang, a.Framework, a.IAC, jarr(a.Addons), a.Profile, a.CI, a.Deploy, a.DDD,
		jarr(a.Agents), a.DryRun, jstr(r.Git), jarr(r.Copied), jarr(r.Plan.Skipped), jarr(r.Plan.Deleted), jarr(r.Warnings), jarr(r.Next))
	if err != nil {
		return fmt.Errorf("writing JSON: %w", err)
	}
	return nil
}

// WriteText prints the human-readable report.
func (r *Report) WriteText(w io.Writer) error {
	a := r.Plan.Answers
	var b bytes.Buffer
	if a.DryRun {
		b.WriteString("DRY RUN: nothing written.\n")
	}
	fmt.Fprintf(&b, "Scaffolded '%s' (%s, %s, ci: %s, deploy: %s) into %s\n", a.Name, a.StackLine(), a.Profile, a.CI, a.Deploy, a.Target)
	fmt.Fprintf(&b, "  copied:  %d files\n", len(r.Copied))
	if r.Git != "" {
		fmt.Fprintf(&b, "  git:     %s\n", r.Git)
	}
	if len(a.Implied) > 0 {
		fmt.Fprintf(&b, "  added for %s: %s (the %s starter needs them)\n", a.Framework, strings.Join(a.Implied, " "), a.Framework)
	}
	if len(r.Plan.Skipped) > 0 {
		b.WriteString("  SKIPPED (already exist, merge by hand):\n")
		for _, s := range r.Plan.Skipped {
			fmt.Fprintf(&b, "    %s\n", s)
		}
	}
	if len(r.Plan.Deleted) > 0 {
		b.WriteString("  LEFT OUT (this project deleted them; --restore writes them again):\n")
		for _, s := range r.Plan.Deleted {
			fmt.Fprintf(&b, "    %s\n", s)
		}
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "  warning: %s\n", w)
	}
	b.WriteString("Next:\n")
	for i, n := range r.Next {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, n)
	}
	if _, err := w.Write(b.Bytes()); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return nil
}

// jsonString marshals a string without HTML escaping.
func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

// Stamp returns the version stamp (schema 2). Its first keys are schema 1's, in schema 1's order and
// format, so a reader of schema 1 (one that takes the first "key": value line it finds) still works; the
// keys schema 2 adds come after them.
//
//	answers:  every remaining choice, so the project can be regenerated exactly (with the top-level ones)
//	template: the kit version, where the kit came from (embedded in aps, or a kit directory), and for an
//	          embedded kit the VCS revision aps was built from
func Stamp(a *domain.Answers, version string, embedded bool, revision string, files []string) []byte {
	source := "directory"
	if embedded {
		source = "embedded"
	} else {
		revision = "" // the binary's revision says nothing about a kit directory
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"standard\": \"agentic-project-standard\",\n  \"version\": \"%s\",\n  \"lang\": \"%s\",\n  \"framework\": \"%s\",\n  \"iac\": \"%s\",\n", version, a.Lang, a.Framework, a.IAC)
	fmt.Fprintf(&b, "  \"addons\": %s,\n  \"profile\": \"%s\",\n  \"ci\": \"%s\",\n  \"deploy\": \"%s\",\n  \"ddd\": %t,\n  \"agents\": %s,\n",
		jarr(a.Addons), a.Profile, a.CI, a.Deploy, a.DDD, jarr(a.Agents))
	fmt.Fprintf(&b, "  \"schema\": %d,\n", StampSchema)
	fmt.Fprintf(&b, "  \"answers\": {\"name\": %s, \"module\": %s, \"no_ai\": %t, \"ai_attribution\": %s, \"python\": %s, \"line_length\": %s},\n",
		jsonString(a.Name), jsonString(a.Module), a.NoAI, jsonString(a.AIAttribution), jsonString(a.Python), jsonString(a.LineLength))
	fmt.Fprintf(&b, "  \"template\": {\"kit_version\": %s, \"source\": %s, \"revision\": %s}", jsonString(version), jsonString(source), jsonString(revision))
	b.WriteString(filesKey(files))
	return b.Bytes()
}

// filesKeyStart begins the "files" key; it is always the stamp's last key, so a re-run can replace it.
const filesKeyStart = ",\n  \"files\": ["

// filesKey is the stamp's last key and its closing brace: one path per line, sorted, so a change to it
// reads well in a diff.
func filesKey(files []string) string {
	sorted := append([]string(nil), files...)
	sort.Strings(sorted)
	var b strings.Builder
	b.WriteString(filesKeyStart)
	for i, f := range sorted {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n    " + jsonString(f))
	}
	if len(sorted) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("]\n}\n")
	return b.String()
}

// StampFiles returns the stamp's "files" and whether it has them (a stamp older than schema 3 doesn't).
func StampFiles(stamp []byte) ([]string, bool) {
	var s struct {
		Files *[]string `json:"files"`
	}
	if json.Unmarshal(stamp, &s) != nil || s.Files == nil {
		return nil, false
	}
	return *s.Files, true
}

// WithStampFiles returns the stamp with its "files" set to files, everything else as it was. It refuses
// a stamp it can't edit safely: not a JSON object, or a "files" key that isn't the last one as Stamp
// writes it.
func WithStampFiles(stamp []byte, files []string) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(stamp, &obj); err != nil {
		return nil, fmt.Errorf("%s isn't a JSON object: %w", StampPath, err)
	}
	head := string(stamp)
	if _, ok := obj["files"]; ok {
		i := strings.LastIndex(head, filesKeyStart)
		if i < 0 {
			return nil, fmt.Errorf("%s has a \"files\" key that isn't the last one as aps writes it", StampPath)
		}
		head = head[:i]
	} else {
		head = strings.TrimRightFunc(head, unicode.IsSpace)
		if !strings.HasSuffix(head, "}") {
			return nil, fmt.Errorf("%s doesn't end with }", StampPath)
		}
		head = strings.TrimRightFunc(strings.TrimSuffix(head, "}"), unicode.IsSpace)
	}
	out := []byte(head + filesKey(files))
	got, ok := StampFiles(out)
	if !ok || len(got) != len(files) {
		return nil, fmt.Errorf("%s can't be updated safely", StampPath)
	}
	var check map[string]json.RawMessage
	if err := json.Unmarshal(out, &check); err != nil || len(check) != len(obj)+boolInt(obj["files"] == nil) {
		return nil, fmt.Errorf("%s can't be updated safely", StampPath)
	}
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
