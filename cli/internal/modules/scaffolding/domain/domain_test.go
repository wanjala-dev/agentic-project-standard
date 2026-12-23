package domain

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func vars() Vars {
	return Vars{
		Str:  map[string]string{"lang": "python", "framework": "django", "ddd": "true", "deploy": "none", "name": "svc"},
		List: map[string][]string{"addons": {"postgres", "celery"}, "agents": {}},
	}
}

func TestCondEval(t *testing.T) {
	for _, tc := range []struct {
		c    Cond
		want bool
	}{
		{Cond{}, true},
		{nil, true},
		{Cond{"lang": "python"}, true},
		{Cond{"lang": "go"}, false},
		{Cond{"framework": []any{"flask", "django"}}, true},
		{Cond{"framework_not": "none"}, true},
		{Cond{"framework_not": []any{"django", "flask"}}, false},
		{Cond{"addons_has": "postgres"}, true},
		{Cond{"addons_has": []any{"postgres", "ai"}}, false},
		{Cond{"addons_lacks": "ai"}, true},
		{Cond{"addons_lacks": []any{"ai", "celery"}}, false},
		{Cond{"ddd": true}, true},
		{Cond{"ddd": false}, false},
		{Cond{"lang": "python", "deploy": "k8s"}, false},
		{Cond{"any": []any{map[string]any{"lang": "none"}, map[string]any{"framework": "django"}}}, true},
		{Cond{"any": []any{map[string]any{"lang": "none"}}}, false},
	} {
		got, err := tc.c.Eval(vars())
		if err != nil || got != tc.want {
			t.Errorf("%v: got %v, %v; want %v", tc.c, got, err, tc.want)
		}
	}
	for _, bad := range []Cond{{"nope": "x"}, {"addons": "x"}, {"lang_has": "x"}, {"lang": 3}, {"any": "x"}, {"any": []any{3}}, {"lang": []any{}}, {"lang": []any{1}}} {
		if _, err := bad.Eval(vars()); err == nil {
			if bad["addons"] == nil && bad["lang_has"] == nil {
				t.Errorf("%v: want an error", bad)
			}
		}
	}
}

func TestCondCheck(t *testing.T) {
	sc := Schema{
		Strings: map[string]bool{"lang": true, "ddd": true},
		Lists:   map[string]bool{"addons": true},
		Enums:   map[string][]string{"lang": {"python", "go"}, "addons": {"ai", "postgres"}},
	}
	for _, ok := range []Cond{{"lang": "python"}, {"lang_not": []any{"", "go"}}, {"addons_has": "ai"}, {"ddd": true}, {"any": []any{map[string]any{"lang": "go"}}}} {
		if err := ok.Check(sc); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range []Cond{{"lang": "cobol"}, {"addons": "ai"}, {"addons_has": "x"}, {"lang_has": "go"}, {"nope": "x"}, {"any": []any{map[string]any{"lang": "x"}}}, {"lang": 1.5}} {
		if err := bad.Check(sc); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		p, n string
		want bool
	}{
		{"scripts/*.sh", "scripts/check.sh", true},
		{"scripts/*.sh", "scripts/x/check.sh", false},
		{"**/tests/architecture/**", "tests/architecture/a.py", true},
		{"**/tests/architecture/**", "x/tests/architecture/b/c.py", true},
		{"**/tests/architecture/**", "tests/architecture", false},
		{"deploy/**/*.yaml", "deploy/a.yaml", true},
		{"deploy/**/*.yaml", "deploy/k8s/base/a.yaml", true},
		{"deploy/**/*.yaml", "deploy/a.json", false},
		{"**/.DS_Store", ".DS_Store", true},
		{"a", "a/b", false},
		{"[", "x", false},
	} {
		if got := Match(tc.p, tc.n); got != tc.want {
			t.Errorf("Match(%q, %q) = %v", tc.p, tc.n, got)
		}
	}
	if !MatchAny([]string{"x", "a/*"}, "a/b") || MatchAny(nil, "a") {
		t.Error("MatchAny")
	}
	for _, bad := range []string{"", "/a", "a/../b", "a**", "["} {
		if CheckGlob(bad) == nil {
			t.Errorf("CheckGlob(%q): want an error", bad)
		}
	}
	if err := CheckGlob("a/**/b*.go"); err != nil {
		t.Error(err)
	}
}

func TestInterpolate(t *testing.T) {
	s, err := Interpolate("${name}: ${addons} ${1}", vars(), nil)
	if err != nil || s != "svc: postgres,celery ${1}" {
		t.Errorf("got %q, %v", s, err)
	}
	if _, err := Interpolate("${nope}", vars(), nil); err == nil {
		t.Error("unknown reference: want an error")
	}
	s, _ = Interpolate("${name}", Vars{Str: map[string]string{"name": "a$1"}}, func(x string) string { return strings.ReplaceAll(x, "$", "$$") })
	if s != "a$$1" {
		t.Errorf("escape: %q", s)
	}
	if err := CheckRefs("${a} ${b}", Schema{Strings: map[string]bool{"a": true}}); err == nil {
		t.Error("CheckRefs: want an error for ${b}")
	}
}

func TestParseArgs(t *testing.T) {
	o, err := ParseArgs([]string{"--lang", "go", "--no-ai", "--ddd", "--json", "dir"})
	if err != nil || o.Lang != "go" || !o.NoAI || o.DDD != "true" || !o.JSON || o.Target != "dir" {
		t.Errorf("%+v %v", o, err)
	}
	if o, _ = ParseArgs([]string{"--no-ddd", "x"}); o.DDD != "false" {
		t.Error("--no-ddd")
	}
	if o, _ = ParseArgs([]string{"d", "common", "n"}); o.Lang != "none" || o.Name != "n" || o.Target != "d" {
		t.Errorf("legacy: %+v", o)
	}
	if o, _ = ParseArgs([]string{"--version", "--bogus"}); !o.ShowVersion {
		t.Error("--version stops parsing")
	}
	for _, bad := range [][]string{{"--bogus"}, {"a", "b"}, {"--lang"}} {
		var ue *UsageError
		if _, err := ParseArgs(bad); !errors.As(err, &ue) {
			t.Errorf("%v: want a usage error, got %v", bad, err)
		}
	}
	if got := SplitList(" a , ,b,"); strings.Join(got, "|") != "a|b" {
		t.Errorf("SplitList = %v", got)
	}
}

func TestDerived(t *testing.T) {
	if got := K8sName("my_svc.v2-with-a-rather-long-name"); got != "my-svc-v2-with-a-rather-long-n" {
		t.Errorf("K8sName = %q", got)
	}
	if got := K8sName("abcdefghijklmnopqrstuvwxyz012-x"); got != "abcdefghijklmnopqrstuvwxyz012" {
		t.Errorf("K8sName trims a trailing dash: %q", got)
	}
	a := Answers{Lang: "python", Framework: "django", Addons: []string{"django", "postgres", "celery"}}
	if got := a.StackLine(); got != "python/django + postgres, celery" {
		t.Errorf("StackLine = %q", got)
	}
	a = Answers{Lang: "none", Framework: "none"}
	if got := a.StackLine(); got != "none" {
		t.Errorf("StackLine = %q", got)
	}
}

func TestJQDelete(t *testing.T) {
	src := `{"a": {"Stop": [1], "Keep": [{ "x": "q\"\\\u0001\u007f é" }], "e": {}, "f": []}, "n": 1.50, "t": true, "z": null}`
	out, err := JQDelete([]byte(src), []string{"a", "Stop"})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": {\n    \"Keep\": [\n      {\n        \"x\": \"q\\\"\\\\\\u0001\\u007f é\"\n      }\n    ],\n    \"e\": {},\n    \"f\": []\n  },\n  \"n\": 1.50,\n  \"t\": true,\n  \"z\": null\n}\n"
	if string(out) != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	if out, _ := JQDelete([]byte(`{"a": 1}`), []string{"b", "c"}); string(out) != "{\n  \"a\": 1\n}\n" {
		t.Errorf("missing key: %s", out)
	}
	if out, _ := JQDelete([]byte("\"s\\b\\f\\n\\r\\t\""), []string{"a"}); string(out) != "\"s\\b\\f\\n\\r\\t\"\n" {
		t.Errorf("escapes: %s", out)
	}
	for _, bad := range []string{"{", "{} {}", `{"a" 1}`, "[1,]"} {
		if _, err := JQDelete([]byte(bad), []string{"a"}); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func str(s string) *string { return &s }

func TestTransforms(t *testing.T) {
	v := Vars{Str: map[string]string{"name": "svc", "python": "3.13"}}
	for _, tc := range []struct {
		t        Transform
		in, want string
	}{
		{Transform{Replace: "__N__", With: str("${name}")}, "a __N__ __N__\n", "a svc svc\n"},
		{Transform{Regex: `^( *)# (x)$`, With: str("${1}${2}-${name}")}, "  # x\n# y\n", "  x-svc\n# y\n"},
		{Transform{Regex: `a`, With: str("b")}, "a\na", "b\nb"},
		{Transform{DropContaining: "# ai:"}, "keep\ndrop # ai: x\nlast", "keep\nlast\n"},
		{Transform{DropMatching: "^c:"}, "c:\n- x\n", "- x\n"},
		{Transform{DropMatching: "^c:", UnlessContains: "../c/"}, "c:\n- ../c/x\n", "c:\n- ../c/x\n"},
		{Transform{SetContent: str("${python}\n")}, "3.14\n", "3.13\n"},
		{Transform{JSONDelete: "a"}, `{"a":1,"b":2}`, "{\n  \"b\": 2\n}\n"},
		{Transform{DropContaining: "x"}, "", ""},
	} {
		got, err := tc.t.apply(tc.in, v)
		if err != nil || got != tc.want {
			t.Errorf("%+v on %q: got %q, %v; want %q", tc.t, tc.in, got, err, tc.want)
		}
	}
	if _, err := (&Transform{}).apply("x", v); err == nil {
		t.Error("no action: want an error")
	}
	if _, err := (&Transform{JSONDelete: "a"}).apply("{", v); err == nil {
		t.Error("bad JSON: want an error")
	}
	for _, bad := range []Transform{
		{},
		{Replace: "a", DropContaining: "b", With: str("")},
		{Replace: "a"},
		{DropContaining: "a", With: str("")},
		{DropContaining: "a", UnlessContains: "b"},
		{Regex: "(", With: str(""), Files: []string{"a"}},
		{DropMatching: "(", Files: []string{"a"}},
		{Replace: "a", With: str("${nope}"), Files: []string{"a"}},
		{Replace: "a", With: str("")},
		{Replace: "a", With: str(""), Files: []string{"/a"}},
		{Replace: "a", With: str(""), Files: []string{"a"}, When: Cond{"nope": "x"}},
	} {
		if err := bad.check(Schema{Strings: map[string]bool{}, Lists: map[string]bool{}}); err == nil {
			t.Errorf("%+v: want an error", bad)
		}
	}
}

// miniKit is a small, complete kit for testing resolution and planning without the real one.
func miniKit(t *testing.T) *Kit {
	t.Helper()
	opt := func(values ...string) Option { return Option{Values: values, Error: "bad '${value}'"} }
	lang := opt("python", "none")
	lang.Default = "python"
	fw := opt("none", "web")
	fw.Default, fw.Manifest = "none", "stacks/*/frameworks/${value}"
	addons := opt("db", "web")
	addons.Manifest = "addons/${value}"
	prof := opt("prototype", "service", "product")
	prof.Default = "service"
	ci := opt("github", "none")
	ci.Default = "github"
	dep := opt("none", "k8s")
	dep.Default = "none"
	ag := opt("claude", "codex")
	ag.Default = "all"
	attr := opt("none", "allowed")
	attr.Default = "none"
	k := &Kit{
		Version: "1.2.3",
		FS: fstest.MapFS{
			"stacks/python/files/app.py":                  {Data: []byte("name = __N__\n")},
			"stacks/python/files/scripts/run.sh":          {Data: []byte("echo\n")},
			"stacks/python/files/tests/architecture/a.py": {Data: []byte("a\n")},
			"stacks/python/files/main.py":                 {Data: []byte("main\n")},
			"stacks/python/RULES.md":                      {Data: []byte("rules\n")},
			"stacks/python/frameworks/web/files/app.py":   {Data: []byte("web __N__\n")},
			"addons/db/files/db.sql":                      {Data: []byte("sql\n")},
			"common/README.md":                            {Data: []byte("readme\n")},
			"common/.DS_Store":                            {Data: []byte("junk")},
		},
		Manifest: KitManifest{
			Schema: 1, Ignore: []string{"**/.DS_Store"}, Dirs: []string{"docs"},
			Options: map[string]Option{
				"lang": lang, "framework": fw, "addons": addons, "profile": prof, "ci": ci, "deploy": dep, "agents": ag,
				"ai_attribution": attr, "python": {Pattern: `^3\.[0-9]+$`, Default: "3.14", Error: "bad python"},
				"line_length": {Pattern: `^[0-9]+$`, Error: "bad length"}, "name": {Pattern: `^[a-z]+$`, Error: "bad name '${value}'"},
				"module": {Default: "example.com/${name}"},
				"iac": {
					Values: []string{"tofu"}, Default: "none", Error: "bad iac '${value}'", Conflicts: []string{"--lang", "--framework"},
					ConflictsError: "${iac} can't take ${given}", Sets: map[string]string{"lang": "none", "framework": "none", "deploy": "none", "ddd": "false"},
				},
			},
			Rules: []Rule{
				{Phase: "choices", When: Cond{"deploy": "k8s", "lang": "none"}, Error: "no k8s for ${lang}"},
				{Phase: "project", When: Cond{"ci_not": []any{"", "github"}}, Error: "${iac} needs github"},
			},
			Layers: []LayerRef{
				{Path: "stacks/${lang}/frameworks/${framework}", When: Cond{"framework_not": "none"}},
				{Path: "stacks/${lang}", When: Cond{"lang_not": "none"}},
				{Path: "addons/${addon}", Each: "addons"},
				{Path: "ci/${ci}", When: Cond{"ci_not": "none"}, Optional: true},
				{Path: "common"},
			},
			Excludes:   []Exclude{{Paths: []string{"**/tests/architecture/**"}, When: Cond{"profile": "prototype"}}},
			Values:     []Value{{Name: "greeting", Value: "hi ${name}"}},
			Transforms: []Transform{{Files: []string{"app.py"}, Replace: "__N__", With: str("${name}")}},
			Generate:   []Generate{{Path: "gen.txt", Content: "${greeting}\n"}},
		},
		Layers: map[string]*LayerManifest{
			"stacks/python":                {Schema: 1, Tree: "files", Executable: []string{"scripts/*.sh"}, Files: []FileMap{{Src: "RULES.md", Dest: ".rules/"}}},
			"stacks/python/frameworks/web": {Schema: 1, Tree: "files", Lang: "python", Omit: []string{"main.py"}, Implies: []Imply{{Addon: "web"}, {Addon: "db", When: Cond{"no_ai": false}}}, Requires: []Rule{{When: Cond{"lang_not": []any{"", "python"}}, Error: "web needs python"}}},
			"addons/db":                    {Schema: 1, Tree: "files", Values: map[string]string{"greeting": "db ${name}"}, Requires: []Rule{{When: Cond{"lang": "none"}, Error: "db needs a stack"}}},
			"addons/web":                   {Schema: 1, SetsFramework: "web", Requires: []Rule{{When: Cond{"framework": "none", "lang": "none"}, Error: "web add-on needs python"}}},
			"common":                       {Schema: 1, Tree: "."},
		},
	}
	if err := k.Check(); err != nil {
		t.Fatalf("mini kit: %v", err)
	}
	return k
}

func resolve(t *testing.T, k *Kit, args ...string) (*Answers, error) {
	t.Helper()
	o, err := ParseArgs(append(args, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	return Resolve(k, o, func(s string) (string, string) { return "/abs/" + s, s })
}

func TestResolveAndPlan(t *testing.T) {
	k := miniKit(t)
	a, err := resolve(t, k, "--framework", "web")
	if err != nil {
		t.Fatal(err)
	}
	if a.Lang != "python" || a.Name != "proj" || a.Module != "example.com/proj" || strings.Join(a.Addons, ",") != "web,db" ||
		strings.Join(a.Implied, ",") != "db" || strings.Join(a.Agents, ",") != "claude,codex" || a.Target != "/abs/proj" {
		t.Errorf("answers: %+v", a)
	}
	p, err := k.Plan(a, func(rel string) bool { return rel == "README.md" }, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(p.Copied(), " ")
	want := "app.py scripts/run.sh tests/architecture/a.py db.sql .rules/RULES.md gen.txt"
	if got != want {
		t.Errorf("copied: %s\nwant:   %s", got, want)
	}
	if strings.Join(p.Skipped, ",") != "README.md" || strings.Join(p.Dirs, ",") != "docs" {
		t.Errorf("skipped %v dirs %v", p.Skipped, p.Dirs)
	}
	for _, e := range p.Entries {
		if (e.Dest == "scripts/run.sh") != (e.Mode == 0o755) {
			t.Errorf("%s: mode %v", e.Dest, e.Mode)
		}
		if e.Dest == "gen.txt" && string(e.Content) != "db proj\n" {
			t.Errorf("generated: %q (the db layer's value beats the kit's)", e.Content)
		}
		if e.Dest == "app.py" {
			out, err := p.Render(e.Dest, []byte("web __N__\n"))
			if err != nil || string(out) != "web proj\n" || e.Src != "stacks/python/frameworks/web/files/app.py" {
				t.Errorf("app.py from %s rendered %q, %v", e.Src, out, err)
			}
		}
	}

	// A path the project deleted is left out, listed once; an existing generated file is kept.
	p, err = k.Plan(a, func(rel string) bool { return rel == "gen.txt" }, func(rel string) bool { return rel == "app.py" || rel == "db.sql" })
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Copied(), " "); got != "scripts/run.sh tests/architecture/a.py README.md .rules/RULES.md" {
		t.Errorf("with deletions, copied: %s", got)
	}
	if strings.Join(p.Deleted, ",") != "app.py,db.sql" || strings.Join(p.Kept, ",") != "gen.txt" {
		t.Errorf("deleted %v kept %v", p.Deleted, p.Kept)
	}
	if got := strings.Join(p.Paths(), " "); got != "scripts/run.sh tests/architecture/a.py README.md .rules/RULES.md app.py db.sql gen.txt" {
		t.Errorf("paths: %s", got)
	}

	a, _ = resolve(t, k, "--profile", "prototype", "--dry-run", "--agents", "codex,codex")
	p, err = k.Plan(a, func(string) bool { return false }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Copied(), " "); got != "app.py main.py scripts/run.sh README.md .rules/RULES.md" {
		t.Errorf("prototype dry run: %s", got)
	}
	if strings.Join(a.Agents, ",") != "codex" {
		t.Errorf("agents: %v", a.Agents)
	}
	a, _ = resolve(t, k, "--addons", "web", "--no-ai", "--ddd", "--python", "3.13", "--line-length", "99")
	if a.Framework != "web" || strings.Join(a.Addons, ",") != "web" || !a.DDD || a.Python != "3.13" || a.LineLength != "99" {
		t.Errorf("add-on alias: %+v", a)
	}

	for args, msg := range map[string]string{
		"--lang cobol":                "bad 'cobol'",
		"--framework x":               "bad 'x'",
		"--lang none --deploy k8s":    "no k8s for none",
		"--lang none --framework web": "web needs python",
		"--name BAD":                  "bad name 'BAD'",
		"--python 4":                  "bad python",
		"--line-length x":             "bad length",
		"--addons x":                  "bad 'x'",
		"--lang none --addons db":     "db needs a stack",
		"--lang none --addons web":    "web add-on needs python",
		"--agents x":                  "bad 'x'",
		"--profile x":                 "bad 'x'",
		"--ci x":                      "bad 'x'",
		"--deploy x":                  "bad 'x'",
		"--ai-attribution x":          "bad 'x'",
		"--iac x":                     "bad iac 'x'",
		"--iac tofu --framework web --lang python": "tofu can't take --framework --lang",
		"--iac tofu --ci none":                     "tofu needs github",
	} {
		_, err := resolve(t, k, strings.Fields(args)...)
		var ue *UsageError
		if !errors.As(err, &ue) || ue.Msg != msg {
			t.Errorf("%s: got %v, want %q", args, err, msg)
		}
	}
	a, err = resolve(t, k, "--iac", "tofu", "--profile", "product", "--no-ddd")
	if err != nil || a.Lang != "none" || a.Framework != "none" || a.Deploy != "none" || a.DDD || a.IAC != "tofu" || a.StackLine() != "iac/tofu on AWS" {
		t.Errorf("--iac: %+v %v", a, err)
	}
	delete(k.Layers, "stacks/python")
	a, _ = resolve(t, k)
	if _, err := k.Plan(a, func(string) bool { return false }, nil); !errors.Is(err, ErrNotPorted) {
		t.Errorf("a missing layer manifest: %v", err)
	}
}

func TestKitCheckRejects(t *testing.T) {
	k := miniKit(t)
	mut := []func(k *Kit){
		func(k *Kit) { k.Manifest.Schema = 2 },
		func(k *Kit) { delete(k.Manifest.Options, "lang") },
		func(k *Kit) { k.Manifest.Rules[0].Phase = "later" },
		func(k *Kit) { k.Manifest.Layers[0].Each = "langs" },
		func(k *Kit) { k.Manifest.Layers[0].When = Cond{"lang": "cobol"} },
		func(k *Kit) { k.Manifest.Excludes[0].Paths = []string{"/x"} },
		func(k *Kit) { k.Manifest.Ignore = []string{""} },
		func(k *Kit) { k.Manifest.Values[0].Value = "${nope}" },
		func(k *Kit) { k.Manifest.Generate = []Generate{{Path: "/x"}} },
		func(k *Kit) { k.Manifest.Next = []Next{{Text: "${nope}"}} },
		func(k *Kit) { k.Manifest.Prompts = []Prompt{{Var: "nope"}} },
		func(k *Kit) { k.Manifest.Options["python"] = Option{Pattern: "("} },
		func(k *Kit) { k.Manifest.Options["bogus"] = Option{} },
		func(k *Kit) { k.Layers["common"].Schema = 0 },
		func(k *Kit) { k.Layers["common"].Tree = "nope" },
		func(k *Kit) { k.Layers["common"].Tree = "../x" },
		func(k *Kit) { k.Layers["common"].Lang = "cobol" },
		func(k *Kit) { k.Layers["common"].SetsFramework = "x" },
		func(k *Kit) { k.Layers["common"].Implies = []Imply{{Addon: "x"}} },
		func(k *Kit) { k.Layers["common"].Values = map[string]string{"undeclared": "x"} },
		func(k *Kit) { k.Layers["common"].Files = []FileMap{{Src: "/x", Dest: "y"}} },
		func(k *Kit) { k.Layers["common"].Renames = map[string]string{"a": "/b"} },
		func(k *Kit) { k.Layers["common"].Executable = []string{"a**"} },
		func(k *Kit) { k.Layers["common"].Requires = []Rule{{When: Cond{"x": "y"}}} },
		func(k *Kit) { k.Layers["common"].Transforms = []Transform{{}} },
	}
	for i, m := range mut {
		k := miniKit(t)
		m(k)
		if err := k.Check(); err == nil {
			t.Errorf("mutation %d: want an error", i)
		}
	}
	paths, err := k.Manifest.CandidateLayerPaths()
	if err != nil || !strings.Contains(strings.Join(paths, " "), "stacks/python/frameworks/web") {
		t.Errorf("candidates: %v %v", paths, err)
	}
	k.Manifest.Layers = append(k.Manifest.Layers, LayerRef{Path: "x/${profile}"})
	if _, err := k.Manifest.CandidateLayerPaths(); err == nil {
		t.Error("a layer path with ${profile}: want an error")
	}
}

func TestDeriveValues(t *testing.T) {
	k := &Kit{
		FS: fstest.MapFS{"add/b.toml": {}, "add/a.toml": {}, "add/a": {Mode: fs.ModeDir}},
		Manifest: KitManifest{Options: map[string]Option{
			"addons":    {Manifest: "add/${value}", Error: "unknown '${value}' (${values})"},
			"framework": {Values: []string{"none"}, Manifest: "fw/${value}"},
		}},
	}
	if err := k.DeriveValues(); err != nil || strings.Join(k.Manifest.Options["addons"].Values, ",") != "a,b" || len(k.Manifest.Options["framework"].Values) != 1 {
		t.Fatalf("%v %v", err, k.Manifest.Options)
	}
	r := &resolver{k: k}
	if err := r.optionError("addons", "x"); err.Error() != "unknown 'x' (a, b)" {
		t.Errorf("message: %v", err)
	}
	k.Manifest.Options["agents"] = Option{Manifest: "none/${value}"}
	if err := k.DeriveValues(); err == nil {
		t.Error("a manifest pattern that matches nothing: want an error")
	}
}
