package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var allowedLayers = map[string]bool{"domain": true, "application": true, "infrastructure": true, "api": true, "workers": true}

// Driving adapters call into the module: HTTP handlers, scheduled and queue entry points.
var drivingLayers = []string{"api", "workers"}

// Storage and network clients. A driving adapter must not import them: reading rows and calling other
// systems belongs behind a port, in infrastructure.
var storageAndClients = []string{
	"database/sql", "net/smtp",
	"github.com/jackc/pgx", "github.com/lib/pq", "github.com/go-sql-driver/", "gorm.io/", "go.mongodb.org/",
	"github.com/redis/", "github.com/aws/aws-sdk-go", "github.com/aws/aws-sdk-go-v2", "github.com/stripe/stripe-go",
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

type ctx struct {
	root, goModule string
	modules        []string
}

func load(t *testing.T) ctx {
	t.Helper()
	root := repoRoot(t)
	// go.mod is at the repository root (so the binary can embed the kit), one level above cli/:
	// the CLI's import path is the module path plus "/cli".
	goModule, err := ModuleName(filepath.Dir(root))
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}
	goModule += "/" + filepath.Base(root)
	modules, err := Modules(root)
	if err != nil {
		t.Fatalf("listing internal/modules: %v", err)
	}
	return ctx{root, goModule, modules}
}

// importsUnder returns the imports of every non-test .go file under dir.
func importsUnder(t *testing.T, dir string) []Import {
	t.Helper()
	files, err := GoFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	var all []Import
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f) //nolint:gosec // scanning this repo's own source files
		if err != nil {
			t.Fatal(err)
		}
		imps, err := ImportsInSource(f, src)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, imps...)
	}
	return all
}

func report(t *testing.T, rule string, violations []string) {
	t.Helper()
	if len(violations) > 0 {
		t.Errorf("%d violation(s) of: %s\n  %s", len(violations), rule, strings.Join(violations, "\n  "))
	}
}

func (c ctx) rel(path string) string {
	r, err := filepath.Rel(c.root, path)
	if err != nil {
		return path
	}
	return r
}

func TestModuleLayout(t *testing.T) {
	c := load(t)
	var v []string
	for _, m := range c.modules {
		entries, _ := os.ReadDir(filepath.Join(c.root, "internal", "modules", m))
		hasApp := false
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if e.Name() == "application" {
				hasApp = true
			}
			if !allowedLayers[e.Name()] {
				v = append(v, fmt.Sprintf("%s/%s: unknown layer", m, e.Name()))
			}
		}
		if !hasApp {
			v = append(v, m+": missing application/")
		}
	}
	report(t, "module layout", v)
}

func TestDomainIsPure(t *testing.T) {
	c := load(t)
	var v []string
	for _, m := range c.modules {
		for _, imp := range importsUnder(t, filepath.Join(c.root, "internal", "modules", m, "domain")) {
			target := Target(c.goModule, imp.Path)
			ok := IsStdlib(imp.Path) ||
				imp.Path == c.goModule+"/internal/sharedkernel" ||
				(len(target) >= 2 && target[0] == m && target[1] == "domain")
			if !ok {
				v = append(v, fmt.Sprintf("%s:%d imports %s", c.rel(imp.File), imp.Line, imp.Path))
			}
		}
	}
	report(t, "domain imports only stdlib, sharedkernel and its own domain", v)
}

func TestApplicationDoesNotImportAdapters(t *testing.T) {
	c := load(t)
	var v []string
	for _, m := range c.modules {
		for _, imp := range importsUnder(t, filepath.Join(c.root, "internal", "modules", m, "application")) {
			if strings.Contains(filepath.ToSlash(imp.File), "/application/providers/") {
				continue
			}
			target := Target(c.goModule, imp.Path)
			if len(target) >= 2 && target[0] == m && (target[1] == "infrastructure" || target[1] == "api") {
				v = append(v, fmt.Sprintf("%s:%d imports %s", c.rel(imp.File), imp.Line, imp.Path))
			}
		}
	}
	report(t, "application depends on ports; wire adapters in application/providers", v)
}

// thinViolation says why a driving adapter of module m may not import path, or "" if it may.
func thinViolation(goModule, m, path string) string {
	for _, banned := range storageAndClients {
		if path == banned || strings.HasPrefix(path, strings.TrimSuffix(banned, "/")+"/") {
			return "a storage or network client: put it behind a port, implemented in infrastructure"
		}
	}
	target := Target(goModule, path)
	if len(target) < 2 || target[0] != m || target[1] == "application" {
		return ""
	}
	for _, layer := range drivingLayers {
		if target[1] == layer {
			return ""
		}
	}
	return "its own " + target[1] + ": call the application layer instead"
}

func TestDrivingAdaptersAreThin(t *testing.T) {
	c := load(t)
	var v []string
	for _, m := range c.modules {
		for _, layer := range drivingLayers {
			for _, imp := range importsUnder(t, filepath.Join(c.root, "internal", "modules", m, layer)) {
				if why := thinViolation(c.goModule, m, imp.Path); why != "" {
					v = append(v, fmt.Sprintf("%s:%d imports %s (%s)", c.rel(imp.File), imp.Line, imp.Path, why))
				}
			}
		}
	}
	report(t, "driving adapters (api, workers) parse the input, call application and map the result", v)
}

func crossModuleEdges(t *testing.T, c ctx) (map[string]map[string]bool, []string) {
	t.Helper()
	graph := map[string]map[string]bool{}
	var private []string
	for _, m := range c.modules {
		graph[m] = map[string]bool{}
		for _, imp := range importsUnder(t, filepath.Join(c.root, "internal", "modules", m)) {
			target := Target(c.goModule, imp.Path)
			if len(target) == 0 || target[0] == m || Shared[target[0]] {
				continue
			}
			graph[m][target[0]] = true
			if len(target) > 1 {
				private = append(private, fmt.Sprintf("%s:%d imports %s", c.rel(imp.File), imp.Line, imp.Path))
			}
		}
	}
	return graph, private
}

func TestModulesTalkThroughPublicAPI(t *testing.T) {
	c := load(t)
	_, private := crossModuleEdges(t, c)
	report(t, "import another module only via its root package (its public API)", private)
}

func TestNoModuleCycles(t *testing.T) {
	c := load(t)
	graph, _ := crossModuleEdges(t, c)
	if cycle := FindCycle(graph); cycle != nil {
		t.Errorf("module import cycle: %s", strings.Join(cycle, " -> "))
	}
}

func TestSharedKernelIsInnermost(t *testing.T) {
	c := load(t)
	var v []string
	for _, imp := range importsUnder(t, filepath.Join(c.root, "internal", "sharedkernel")) {
		if strings.HasPrefix(imp.Path, c.goModule+"/internal/modules/") {
			v = append(v, fmt.Sprintf("%s:%d imports %s", c.rel(imp.File), imp.Line, imp.Path))
		}
	}
	report(t, "sharedkernel imports no module", v)
}

// FindCycle returns one cycle in the graph, or nil.
func FindCycle(graph map[string]map[string]bool) []string {
	const open, done = 1, 2
	state := map[string]int{}
	var stack []string
	var visit func(string) []string
	visit = func(n string) []string {
		state[n] = open
		stack = append(stack, n)
		next := make([]string, 0, len(graph[n]))
		for k := range graph[n] {
			next = append(next, k)
		}
		sort.Strings(next)
		for _, k := range next {
			if state[k] == open {
				for i, s := range stack {
					if s == k {
						return append(append([]string{}, stack[i:]...), k)
					}
				}
			}
			if state[k] == 0 {
				if c := visit(k); c != nil {
					return c
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = done
		return nil
	}
	keys := make([]string, 0, len(graph))
	for k := range graph {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if state[k] == 0 {
			if c := visit(k); c != nil {
				return c
			}
		}
	}
	return nil
}
