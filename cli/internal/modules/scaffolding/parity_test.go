package scaffolding_test

// Parity: for every option set the engine supports, the Go engine (with the kit embedded in the test
// binary) and scaffold.sh (run from this checkout) must write the same tree (paths, bytes, modes, empty
// directories), report the same skipped files, print the same --json and text reports, and fail the same
// way (exit code and message). Run with APS_PARITY=1 (needs bash, git and jq); selftest/run.sh cli does.
//
// Known scaffold.sh bugs the engine fixes are normalized in exactly one place (normalizeBash) and each
// is proven separately in TestParityKnownBashBugs, so a normalization can't hide anything else.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding"
)

func parityKit(t *testing.T) string {
	t.Helper()
	if os.Getenv("APS_PARITY") != "1" {
		t.Skip("set APS_PARITY=1 to compare the engine with scaffold.sh (needs bash, git, jq)")
	}
	for _, tool := range []string{"bash", "git", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("APS_PARITY=1 needs %s: %v", tool, err)
		}
	}
	kit, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "skills", "agentic-project-standard"))
	if err != nil {
		t.Fatal(err)
	}
	return kit
}

type run struct {
	code           int
	stdout, stderr string
}

func runBash(t *testing.T, kit, dir, stdin string, args []string) run {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "bash", append([]string{filepath.Join(kit, "scaffold.sh")}, args...)...) // #nosec G204 -- the kit's own script
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	code := 0
	if err := cmd.Run(); err != nil {
		ee := &exec.ExitError{}
		if !asExit(err, &ee) {
			t.Fatalf("running scaffold.sh: %v", err)
		}
		code = ee.ExitCode()
	}
	return run{code, out.String(), errb.String()}
}

func asExit(err error, target **exec.ExitError) bool {
	ee, ok := err.(*exec.ExitError) //nolint:errorlint // exec returns the concrete type
	if ok {
		*target = ee
	}
	return ok
}

func runEngine(dir, stdin string, args []string) run {
	var out, errb bytes.Buffer
	e := scaffolding.New(scaffolding.Config{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb})
	code := e.Scaffold(context.Background(), "", dir, args)
	return run{code, out.String(), errb.String()}
}

// tree describes a directory: every path (directories with a trailing /), with mode and content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return out
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == ".git" {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", p, err)
		}
		if d.IsDir() {
			out[rel+"/"] = info.Mode().String()
			return nil
		}
		data, err := os.ReadFile(p) // #nosec G304 G122 -- a test's own temp tree
		if err != nil {
			return fmt.Errorf("reading %s: %w", p, err)
		}
		out[rel] = info.Mode().String() + "\n" + string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// stampV1 projects a schema-2 stamp onto schema 1: drop the keys schema 2 adds after "agents".
func stampV1(s string) string {
	if i := strings.Index(s, ",\n  \"schema\": "); i >= 0 {
		return s[:i] + "\n}\n"
	}
	return s
}

func diffTrees(a, b map[string]string) []string {
	var d []string
	for k, va := range a {
		vb, ok := b[k]
		switch {
		case !ok:
			d = append(d, "only in scaffold.sh: "+k)
		case k == ".agentic-standard.json" || strings.HasSuffix(k, "/.agentic-standard.json"):
			if stampV1(va) != vb && stampV1(vb) != va && stampV1(va) != stampV1(vb) {
				d = append(d, fmt.Sprintf("stamp differs:\n--- scaffold.sh\n%s\n--- engine\n%s", va, vb))
			}
		case va != vb:
			d = append(d, fmt.Sprintf("differs: %s\n--- scaffold.sh\n%.600s\n--- engine\n%.600s", k, va, vb))
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			d = append(d, "only in engine: "+k)
		}
	}
	sort.Strings(d)
	return d
}

// normalizeJSON makes two reports comparable: roots replaced, copied and skipped sorted (scaffold.sh
// lists a layer's files in readdir order, which depends on the filesystem), key order checked.
func normalizeJSON(t *testing.T, s string, roots ...string) string {
	t.Helper()
	for _, r := range roots {
		s = strings.ReplaceAll(s, r, "ROOT")
	}
	var keys []string
	dec := json.NewDecoder(strings.NewReader(s))
	if _, err := dec.Token(); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, s)
	}
	for dec.More() {
		k, _ := dec.Token()
		keys = append(keys, fmt.Sprint(k))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"copied", "skipped"} {
		if l, ok := m[k].([]any); ok {
			strs := make([]string, len(l))
			for i, x := range l {
				strs[i] = fmt.Sprint(x)
			}
			sort.Strings(strs)
			if k == "skipped" { // scaffold.sh may list a path twice (TestParityKnownBashBugs); the engine never does
				var dedup []string
				for i, x := range strs {
					if i == 0 || x != strs[i-1] {
						dedup = append(dedup, x)
					}
				}
				strs = dedup
			}
			m[k] = strs
		}
	}
	out, _ := json.Marshal(m)
	return strings.Join(keys, ",") + "\n" + string(out)
}

// splitJSON splits output into what comes before a JSON report (interactive prompts) and the report.
func splitJSON(s string) (string, string) {
	if strings.HasPrefix(s, "{") {
		return "", s
	}
	if i := strings.Index(s, "\n{"); i >= 0 {
		return s[:i+1], s[i+1:]
	}
	return s, ""
}

// normalizeText replaces roots and sorts the SKIPPED block.
func normalizeText(s string, roots ...string) string {
	for _, r := range roots {
		s = strings.ReplaceAll(s, r, "ROOT")
	}
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  SKIPPED") {
			j := i + 1
			for j < len(lines) && strings.HasPrefix(lines[j], "    ") {
				j++
			}
			sort.Strings(lines[i+1 : j])
			i = j
		}
	}
	return strings.Join(lines, "\n")
}

// normalizeBash applies the known-bug normalizations (see TestParityKnownBashBugs): scaffold.sh lists a
// file shadowed by two layers twice in SKIPPED.
func normalizeBash(r run) run {
	var out []string
	seen := map[string]bool{}
	inSkipped := false
	for _, l := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(l, "  SKIPPED") {
			inSkipped = true
		} else if !strings.HasPrefix(l, "    ") {
			inSkipped = false
		}
		if inSkipped && strings.HasPrefix(l, "    ") {
			if seen[l] {
				continue
			}
			seen[l] = true
		}
		out = append(out, l)
	}
	r.stdout = strings.Join(out, "\n")
	return r
}

type pcase struct {
	name   string
	args   []string // without the target
	stdin  string
	target string // relative target ("" = proj)
	setup  func(dir string)
	noTree bool
}

// compare runs one case through both and reports every difference.
func compare(t *testing.T, kit string, c pcase) {
	t.Helper()
	base := t.TempDir()
	shRoot, goRoot := filepath.Join(base, "sh"), filepath.Join(base, "go")
	target := c.target
	if target == "" {
		target = "proj"
	}
	for _, r := range []string{shRoot, goRoot} {
		if err := os.MkdirAll(r, 0o755); err != nil { // #nosec G301 -- a test's temp tree
			t.Fatal(err)
		}
		if c.setup != nil {
			c.setup(filepath.Join(r, target))
		}
	}
	args := c.args
	if target != "-" {
		args = append(append([]string{}, c.args...), target)
	}
	sh := normalizeBash(runBash(t, kit, shRoot, c.stdin, args))
	gr := runEngine(goRoot, c.stdin, args)
	if sh.code != gr.code {
		t.Errorf("%s: exit code: scaffold.sh %d, engine %d\nsh stderr: %s\ngo stderr: %s", c.name, sh.code, gr.code, sh.stderr, gr.stderr)
		return
	}
	if sh.stderr != gr.stderr {
		t.Errorf("%s: stderr:\n--- scaffold.sh\n%s--- engine\n%s", c.name, sh.stderr, gr.stderr)
	}
	if _, j := splitJSON(gr.stdout); j != "" {
		var rep struct{ Skipped []string }
		_ = json.Unmarshal([]byte(j), &rep)
		seen := map[string]bool{}
		for _, s := range rep.Skipped {
			if seen[s] {
				t.Errorf("%s: the engine lists %s twice in skipped", c.name, s)
			}
			seen[s] = true
		}
	}
	shPre, shJSON := splitJSON(sh.stdout)
	goPre, goJSON := splitJSON(gr.stdout)
	if shJSON != "" || goJSON != "" {
		if normalizeText(shPre, shRoot) != normalizeText(goPre, goRoot) {
			t.Errorf("%s: output before the JSON:\n--- scaffold.sh\n%s--- engine\n%s", c.name, shPre, goPre)
		}
		if a, b := normalizeJSON(t, shJSON, shRoot), normalizeJSON(t, goJSON, goRoot); a != b {
			t.Errorf("%s: --json report:\n--- scaffold.sh\n%s\n--- engine\n%s", c.name, a, b)
		}
	} else if a, b := normalizeText(sh.stdout, shRoot), normalizeText(gr.stdout, goRoot); a != b {
		t.Errorf("%s: report:\n--- scaffold.sh\n%s\n--- engine\n%s", c.name, a, b)
	}
	if c.noTree || sh.code != 0 {
		return
	}
	if d := diffTrees(tree(t, shRoot), tree(t, goRoot)); len(d) > 0 {
		if len(d) > 8 {
			d = append(d[:8], fmt.Sprintf("... and %d more", len(d)-8))
		}
		t.Errorf("%s: trees differ:\n%s", c.name, strings.Join(d, "\n"))
	}
}

// A dimension of the option space: each value is a list of arguments ("" = leave the option out).
type dim struct {
	name   string
	values [][]string
}

func split(s string) []string { return strings.Fields(s) }

// parityDims spans every choice the engine supports (Python, its frameworks and add-ons, and --lang none).
func parityDims() []dim {
	return []dim{
		{"stack", [][]string{
			split("--lang python"), split("--lang python --addons celery"), split("--lang python --addons postgres"),
			split("--lang python --addons celery,postgres"), split("--framework django"), split("--framework django --no-ai"),
			split("--addons django"), split("--framework flask"), split("--framework flask --addons postgres"),
			split("--lang none"), split("--lang none --addons postgres"),
		}},
		{"profile", [][]string{split("--profile prototype"), split("--profile service"), split("--profile product"), nil}},
		{"ci", [][]string{split("--ci github"), split("--ci gitlab"), split("--ci buildkite"), split("--ci none")}},
		{"deploy", [][]string{nil, split("--deploy k8s")}},
		{"ddd", [][]string{nil, split("--ddd"), split("--no-ddd")}},
		{"agents", [][]string{nil, split("--agents claude"), split("--agents codex,cursor"), split("--agents copilot,gemini,claude")}},
		{"attr", [][]string{nil, split("--ai-attribution allowed"), split("--ai-attribution none")}},
		{"python", [][]string{nil, split("--python 3.13")}},
		{"linelen", [][]string{nil, split("--line-length 100")}},
		{"name", [][]string{nil, split("--name my_svc.v2-with-a-rather-long-name")}},
		{"output", [][]string{nil, split("--json"), split("--dry-run"), split("--json --dry-run")}},
	}
}

func valid(choice []int, dims []dim) bool {
	stack := strings.Join(dims[0].values[choice[0]], " ")
	deploy := len(dims[3].values[choice[3]]) > 0
	return !strings.Contains(stack, "--lang none") || !deploy
}

// pairwise returns option sets that cover every valid pair of values from two dimensions (a greedy
// covering array, seeded so the set is the same on every run).
func pairwise(dims []dim) [][]int {
	type pair struct{ d1, v1, d2, v2 int }
	uncovered := map[pair]bool{}
	var order []pair // the pairs in a fixed order, so the plan doesn't depend on map iteration
	for d1 := range dims {
		for d2 := d1 + 1; d2 < len(dims); d2++ {
			for v1 := range dims[d1].values {
				for v2 := range dims[d2].values {
					choice := make([]int, len(dims))
					choice[d1], choice[d2] = v1, v2
					if valid(choice, dims) {
						uncovered[pair{d1, v1, d2, v2}] = true
						order = append(order, pair{d1, v1, d2, v2})
					}
				}
			}
		}
	}
	rng := rand.New(rand.NewSource(1)) // #nosec G404 -- a deterministic test plan, not security
	var rows [][]int
	for len(uncovered) > 0 {
		var best []int
		bestN := -1
		for c := 0; c < 300; c++ {
			row := make([]int, len(dims))
			for i, d := range dims {
				row[i] = rng.Intn(len(d.values))
			}
			if c == 0 { // seed the first candidate with an uncovered pair so progress is guaranteed
				for _, p := range order {
					if uncovered[p] {
						row[p.d1], row[p.d2] = p.v1, p.v2
						break
					}
				}
			}
			if !valid(row, dims) {
				continue
			}
			n := 0
			for p := range uncovered {
				if row[p.d1] == p.v1 && row[p.d2] == p.v2 {
					n++
				}
			}
			if n > bestN {
				best, bestN = row, n
			}
		}
		if bestN <= 0 {
			continue
		}
		for p := range uncovered {
			if best[p.d1] == p.v1 && best[p.d2] == p.v2 {
				delete(uncovered, p)
			}
		}
		rows = append(rows, best)
	}
	return rows
}

func TestParityPairwise(t *testing.T) {
	kit := parityKit(t)
	dims := parityDims()
	rows := pairwise(dims)
	t.Logf("%d option sets cover every pair of the %d dimensions", len(rows), len(dims))
	for i, row := range rows {
		var args []string
		for d, v := range row {
			args = append(args, dims[d].values[v]...)
		}
		c := pcase{name: fmt.Sprintf("set %d: %s", i+1, strings.Join(args, " ")), args: args}
		t.Run(fmt.Sprint(i+1), func(t *testing.T) { compare(t, kit, c) })
	}
}

func write(path, content string, mode fs.FileMode) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755) // #nosec G301 -- a test's temp tree
	_ = os.WriteFile(path, []byte(content), mode)
}

func TestParityCases(t *testing.T) {
	kit := parityKit(t)
	existing := func(dir string) {
		write(filepath.Join(dir, "AGENTS.md"), "# mine\n", 0o644)
		write(filepath.Join(dir, "pyproject.toml"), "[project]\nname = \"mine\"\n", 0o644)
		write(filepath.Join(dir, "scripts", "check.sh"), "#!/bin/sh\necho mine\n", 0o755)
		write(filepath.Join(dir, ".agentic-standard.json"), "{}\n", 0o644)
		write(filepath.Join(dir, "docs", "adr", "0001-record-architecture-decisions.md"), "mine\n", 0o644)
		write(filepath.Join(dir, ".claude", "settings.json"), "{}\n", 0o644)
	}
	cases := []pcase{
		{name: "legacy python", args: nil, target: "-", setup: nil},
		{name: "existing files are skipped", args: split("--framework django --deploy k8s"), setup: existing},
		{name: "existing files, dry run", args: split("--framework flask --addons postgres --dry-run --json"), setup: existing},
		{name: "prototype over existing settings", args: split("--lang python --profile prototype"), setup: existing},
		{name: "relative nested target", args: split("--lang python --ci gitlab"), target: "a/b/svc"},
		{name: "dot-slash target, dry run", args: split("--lang none --json --dry-run"), target: "./x"},
		{name: "interactive", args: split("--interactive"), target: "-", stdin: "ia\npython\ndjango\nnone\nproduct\ngitlab\nk8s\nia-svc\n"},
		{name: "interactive retries a bad choice", args: split("--interactive --json"), target: "-", stdin: "ib\ncobol\npython\nnone\ncelery\nnope\nservice\nbuildkite\nnone\n\n"},
		{name: "interactive with no input", args: split("--interactive"), target: "-", stdin: "ic\npython\n", noTree: true},
		{name: "no target and no terminal", args: nil, target: "-", noTree: true},
		{name: "version", args: split("--version"), target: "-", noTree: true},
		{name: "addons with spaces and repeats of nothing", args: []string{"--addons", " celery , postgres ", "--lang", "python"}},
	}
	// legacy forms: <dir> python [name], <dir> common
	cases[0] = pcase{name: "legacy python", args: split("leg python leg-name"), target: "-"}
	cases = append(cases, pcase{name: "legacy common", args: split("legc common"), target: "-"})
	for _, bad := range []string{
		"--lang cobol", "--framework bogus", "--lang go --framework django", "--lang ruby --framework none",
		"--profile huge", "--ci jenkins", "--deploy nomad", "--lang none --deploy k8s", "--ai-attribution maybe",
		"--python 3", "--python 2.7", "--line-length abc", "--name Bad", "--addons bogus", "--addons ai",
		"--lang none --addons celery", "--framework flask --addons django", "--agents bogus", "--bogus",
		"--framework django --lang go", "--addons django --lang none", "--addons celery,ai",
		// --iac (an infrastructure repo): its value, the app options it refuses, its CI rule. The
		// OpenTofu layer itself is ported in the next step; until then only rejections are compared.
		"--iac terraform", "--iac bogus --lang go", "--iac opentofu --lang python", "--iac opentofu --ddd --module x/y",
		"--iac opentofu --framework django --addons celery --deploy k8s --no-ai", "--iac opentofu --ci gitlab",
		"--iac opentofu --ci jenkins",
	} {
		cases = append(cases, pcase{name: "rejects " + bad, args: split(bad), noTree: true})
	}
	cases = append(cases, pcase{name: "rejects two targets", args: split("one two"), target: "-", noTree: true})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { compare(t, kit, c) })
	}
}

// TestParityRescaffold: scaffolding over a scaffold writes nothing and skips everything, in both.
func TestParityRescaffold(t *testing.T) {
	kit := parityKit(t)
	for _, opts := range []string{"--framework django --deploy k8s --profile product", "--lang none --ci gitlab"} {
		c := pcase{name: "re-scaffold " + opts, args: split(opts)}
		c.setup = func(dir string) {
			if r := runBash(t, kit, filepath.Dir(dir), "", append(split(opts), filepath.Base(dir))); r.code != 0 {
				t.Fatalf("first scaffold: %s", r.stderr)
			}
			_ = os.RemoveAll(filepath.Join(dir, ".git")) // the second run's git note is then the same in both
		}
		compare(t, kit, c)
	}
}

// TestParityKnownBashBugs proves each scaffold.sh bug the engine fixes, so the normalizations above
// stay honest. scaffold.sh gets the same fixes once it may change (see the ADR).
func TestParityKnownBashBugs(t *testing.T) {
	kit := parityKit(t)
	base := t.TempDir()
	// 1. A file two layers provide, already in the project, is listed twice in SKIPPED by scaffold.sh.
	for _, side := range []string{"sh", "go"} {
		write(filepath.Join(base, side, "p", "Dockerfile"), "FROM scratch\n", 0o644)
	}
	sh := runBash(t, kit, filepath.Join(base, "sh"), "", split("--framework flask --json --dry-run p"))
	gr := runEngine(filepath.Join(base, "go"), "", split("--framework flask --json --dry-run p"))
	if strings.Count(sh.stdout, `"Dockerfile"`) != 2 || strings.Count(gr.stdout, `"Dockerfile"`) != 1 {
		t.Errorf("duplicate skip: scaffold.sh lists Dockerfile %d times (bug: 2), the engine %d (want 1)",
			strings.Count(sh.stdout, `"Dockerfile"`), strings.Count(gr.stdout, `"Dockerfile"`))
	}
	// 2. A rejected choice found after the target is created leaves an empty directory behind.
	sh = runBash(t, kit, filepath.Join(base, "sh"), "", split("--name Bad newdir"))
	gr = runEngine(filepath.Join(base, "go"), "", split("--name Bad newdir"))
	_, shErr := os.Stat(filepath.Join(base, "sh", "newdir"))
	_, goErr := os.Stat(filepath.Join(base, "go", "newdir"))
	if sh.code != 1 || gr.code != 1 || shErr != nil || !os.IsNotExist(goErr) {
		t.Errorf("rejected name: scaffold.sh leaves the directory (bug: %v), the engine must not (%v)", shErr == nil, goErr)
	}
	// 3. An add-on listed twice is copied, stamped and shown twice by scaffold.sh.
	sh = runBash(t, kit, filepath.Join(base, "sh"), "", split("--addons celery,celery --json --dry-run q"))
	gr = runEngine(filepath.Join(base, "go"), "", split("--addons celery,celery --json --dry-run q"))
	if !strings.Contains(sh.stdout, `"addons": ["celery", "celery"]`) || !strings.Contains(gr.stdout, `"addons": ["celery"]`) {
		t.Errorf("repeated add-on:\nscaffold.sh: %.200s\nengine: %.200s", sh.stdout, gr.stdout)
	}
	// 4. scaffold.sh chmods the project's own scripts/*.sh even when it skips them; the engine changes
	// nothing it didn't write.
	for _, side := range []string{"sh", "go"} {
		write(filepath.Join(base, side, "m", "scripts", "mine.sh"), "echo mine\n", 0o644)
	}
	runBash(t, kit, filepath.Join(base, "sh"), "", split("--lang none --ci none m"))
	runEngine(filepath.Join(base, "go"), "", split("--lang none --ci none m"))
	shSt, _ := os.Stat(filepath.Join(base, "sh", "m", "scripts", "mine.sh"))
	goSt, _ := os.Stat(filepath.Join(base, "go", "m", "scripts", "mine.sh"))
	if shSt == nil || goSt == nil || shSt.Mode().Perm()&0o100 == 0 || goSt.Mode().Perm() != 0o644 {
		t.Errorf("existing script modes: scaffold.sh %v (bug: made executable), engine %v (want -rw-r--r--)", shSt.Mode(), goSt.Mode())
	}
	// 5. An add-on name is checked against a directory, so a path is accepted and the run then fails
	// half-way through copying.
	sh = runBash(t, kit, filepath.Join(base, "sh"), "", split("--addons ../addons --dry-run r"))
	gr = runEngine(filepath.Join(base, "go"), "", split("--addons ../addons --dry-run r"))
	if gr.code != 1 || !strings.Contains(gr.stderr, "unknown add-on '../addons'") {
		t.Errorf("add-on path: engine exit %d %q, want the unknown add-on error (scaffold.sh: exit %d)", gr.code, gr.stderr, sh.code)
	}
}
