package scaffolding_test

// Parity: for every option set the engine supports, the Go engine (with the kit embedded in the test
// binary) and scaffold.sh (run from this checkout) must write the same tree (paths, bytes, modes, empty
// directories), report the same skipped files, print the same --json and text reports, and fail the same
// way (exit code and message). Run with APS_PARITY=1 (needs bash, git and jq); selftest/run.sh cli does.
//
// Nothing is normalized but the temporary directories' paths: the reports are compared byte for byte,
// in order. TestParityFixedBashBugs keeps the six scaffold.sh bugs the first comparison found fixed in both.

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

// normalizeJSON replaces the roots and checks the report is one JSON document.
func normalizeJSON(t *testing.T, s string, roots ...string) string {
	t.Helper()
	for _, r := range roots {
		s = strings.ReplaceAll(s, r, "ROOT")
	}
	if !json.Valid([]byte(s)) {
		t.Errorf("report is not JSON:\n%s", s)
	}
	return s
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

// normalizeText replaces the roots.
func normalizeText(s string, roots ...string) string {
	for _, r := range roots {
		s = strings.ReplaceAll(s, r, "ROOT")
	}
	return s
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
	sh := runBash(t, kit, shRoot, c.stdin, args)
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

// parityDims spans every choice the kit offers: every stack, framework and add-on, --iac, and the options
// that change files.
func parityDims() []dim {
	return []dim{
		{"stack", [][]string{
			split("--lang python"), split("--lang python --addons celery"), split("--lang python --addons postgres"),
			split("--lang python --addons celery,postgres"), split("--framework django"), split("--framework django --no-ai"),
			split("--addons django"), split("--framework flask"), split("--framework flask --addons postgres"),
			split("--lang typescript"), split("--lang typescript --addons postgres"), split("--framework encore"),
			split("--lang go"), split("--lang go --module example.org/acme/svc --addons postgres"), split("--lang rust"),
			split("--lang ruby"), split("--framework rails"), split("--lang none"), split("--lang none --addons postgres"),
			split("--iac opentofu"),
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

// valid rejects combinations scaffold.sh refuses (those are compared as rejections instead).
func valid(choice []int, dims []dim) bool {
	stack := strings.Join(dims[0].values[choice[0]], " ")
	deploy := len(dims[3].values[choice[3]]) > 0
	ci := strings.Join(dims[2].values[choice[2]], " ")
	ddd := strings.Join(dims[4].values[choice[4]], " ")
	switch {
	case strings.Contains(stack, "--lang none") && deploy:
		return false
	case strings.Contains(stack, "--iac"):
		return !deploy && ddd != "--ddd" && (ci == "--ci github" || ci == "--ci none")
	}
	return true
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
	// The core self-test's leftover scan: every stack, framework and CI under one distinctive name.
	for _, spec := range []string{
		"--lang python", "--framework django --deploy k8s", "--framework flask --addons postgres",
		"--framework encore --deploy k8s", "--lang ruby --deploy k8s", "--lang typescript --deploy k8s", "--lang go", "--lang rust", "--lang none",
	} {
		for _, ci := range []string{"github", "gitlab", "buildkite"} {
			cases = append(cases, pcase{name: "leftover scan: " + spec + " --ci " + ci, args: split(spec + " --ci " + ci + " --name zebra-api")})
		}
	}
	// The cli self-test's option sets.
	for _, opts := range []string{
		"--lang go --profile product --ci gitlab", "--framework django --deploy k8s --agents claude,codex",
		"--lang typescript --no-ddd --ai-attribution allowed --line-length 100 --name web-app", "--lang none --ci none",
		"--lang rust --addons postgres --json --dry-run",
	} {
		cases = append(cases, pcase{name: "cli set: " + opts, args: split(opts)})
	}
	cases = append(cases,
		pcase{name: "iac, prototype, no CI", args: split("--iac opentofu --profile prototype --ci none --no-ddd --name infra.live")},
		pcase{name: "interactive iac", args: split("--interactive"), target: "-", stdin: "infra\nopentofu\nproduct\nnone\n\n"},
		pcase{name: "interactive go", args: split("--interactive"), target: "-", stdin: "ig\ngo\npostgres\nproduct\ngitlab\nk8s\nig-svc\nexample.com/acme/ig\n"},
		pcase{name: "interactive typescript encore", args: split("--interactive"), target: "-", stdin: "it\ntypescript\nencore\nnone\nservice\nbuildkite\nk8s\n\n"},
		pcase{name: "interactive ruby", args: split("--interactive"), target: "-", stdin: "ir\nruby\nnone\nservice\ngithub\nnone\n\n"},
		pcase{name: "existing go files", args: split("--lang go --deploy k8s"), setup: func(dir string) {
			write(filepath.Join(dir, "go.mod"), "module mine\n", 0o644)
			write(filepath.Join(dir, "scripts", "check.sh"), "#!/bin/sh\n", 0o644)
		}},
	)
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

// TestParityFixedBashBugs keeps fixed, in scaffold.sh and the engine alike, the six scaffold.sh bugs the
// first comparison found (docs/adr/0002, "scaffold.sh bugs the parity test found").
func TestParityFixedBashBugs(t *testing.T) {
	kit := parityKit(t)
	base := t.TempDir()
	both := func(dir string, args ...string) (run, run) {
		for _, side := range []string{"sh", "go"} {
			_ = os.MkdirAll(filepath.Join(base, side, dir), 0o755) // #nosec G301 -- a test's temp tree
		}
		return runBash(t, kit, filepath.Join(base, "sh", dir), "", args), runEngine(filepath.Join(base, "go", dir), "", args)
	}
	// 1. A file two layers provide, already in the project, is listed once in skipped.
	for _, side := range []string{"sh", "go"} {
		write(filepath.Join(base, side, "1", "p", "Dockerfile"), "FROM scratch\n", 0o644)
	}
	sh, gr := both("1", split("--framework flask --json --dry-run p")...)
	for name, r := range map[string]run{"scaffold.sh": sh, "engine": gr} {
		if n := strings.Count(r.stdout, `"Dockerfile"`); n != 1 {
			t.Errorf("%s lists Dockerfile %d times in skipped", name, n)
		}
	}
	// 2. A choice rejected after the directory would be created leaves nothing behind.
	both("2", split("--name Bad newdir")...)
	both("2", split("--agents bogus newdir2")...)
	for _, side := range []string{"sh", "go"} {
		for _, d := range []string{"newdir", "newdir2"} {
			if _, err := os.Stat(filepath.Join(base, side, "2", d)); err == nil {
				t.Errorf("%s: a rejected scaffold left %s behind", side, d)
			}
		}
	}
	// 3. An add-on or agent listed twice counts once.
	sh, gr = both("3", split("--addons celery,celery --agents codex,codex --json --dry-run q")...)
	for name, r := range map[string]run{"scaffold.sh": sh, "engine": gr} {
		if !strings.Contains(r.stdout, `"addons": ["celery"]`) || !strings.Contains(r.stdout, `"agents": ["codex"]`) {
			t.Errorf("%s repeats an add-on or agent: %.300s", name, r.stdout)
		}
	}
	// 4. The project's own scripts keep their modes.
	for _, side := range []string{"sh", "go"} {
		write(filepath.Join(base, side, "4", "m", "scripts", "mine.sh"), "echo mine\n", 0o644)
	}
	both("4", split("--lang none --ci none m")...)
	for _, side := range []string{"sh", "go"} {
		if st, err := os.Stat(filepath.Join(base, side, "4", "m", "scripts", "mine.sh")); err != nil || st.Mode().Perm() != 0o644 {
			t.Errorf("%s changed the mode of the project's own script", side)
		}
	}
	// 5. An add-on name is one of the add-ons, not a path.
	sh, gr = both("5", split("--addons ../addons r")...)
	for name, r := range map[string]run{"scaffold.sh": sh, "engine": gr} {
		if r.code != 1 || r.stderr != "error: unknown add-on '../addons' (django, celery, ai, postgres)\n" {
			t.Errorf("%s: add-on path: exit %d %q", name, r.code, r.stderr)
		}
	}
	// 6. Files are listed in the same order everywhere (byte order within a layer), so the reports are
	// compared unsorted by every other test here; check it directly once too.
	sh, gr = both("6", split("--lang python --json --dry-run o")...)
	if strings.ReplaceAll(sh.stdout, filepath.Join(base, "sh"), "") != strings.ReplaceAll(gr.stdout, filepath.Join(base, "go"), "") {
		t.Errorf("reports differ:\n%s\n%s", sh.stdout, gr.stdout)
	}
}
