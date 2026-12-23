package architecture

import "testing"

// The tests that guard the guards: every other test asserts an absence, so the scanner must be
// proven to find what it claims to find.

func TestScannerFindsEveryImportForm(t *testing.T) {
	src := []byte(`package x
import "fmt"
import (
	alias "example.com/app/internal/modules/billing/domain"
	_ "example.com/app/internal/modules/identity"
	. "strings"
)
// import "commented/out"
var s = "import \"not/an/import\""
`)
	imps, err := ImportsInSource("x.go", src)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, i := range imps {
		got[i.Path] = true
	}
	for _, want := range []string{"fmt", "example.com/app/internal/modules/billing/domain", "example.com/app/internal/modules/identity", "strings"} {
		if !got[want] {
			t.Errorf("scanner missed %q (found %v)", want, got)
		}
	}
	if got["commented/out"] || got["not/an/import"] {
		t.Errorf("scanner reported a comment or string as an import: %v", got)
	}
}

func TestTargetAndStdlib(t *testing.T) {
	if got := Target("example.com/app", "example.com/app/internal/modules/billing/domain"); len(got) != 2 || got[0] != "billing" || got[1] != "domain" {
		t.Errorf("Target = %v", got)
	}
	if Target("example.com/app", "github.com/x/y") != nil {
		t.Error("external path should not resolve to a module")
	}
	if !IsStdlib("net/http") || IsStdlib("github.com/x/y") {
		t.Error("IsStdlib misclassified")
	}
}

func TestFindCycle(t *testing.T) {
	if c := FindCycle(map[string]map[string]bool{"a": {"b": true}, "b": {"a": true}}); c == nil {
		t.Error("expected a cycle")
	}
	if c := FindCycle(map[string]map[string]bool{"a": {"b": true}, "b": {}}); c != nil {
		t.Errorf("unexpected cycle %v", c)
	}
}
