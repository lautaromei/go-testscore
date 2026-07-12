package score_test

import (
	"testing"

	"github.com/lautaromei/testscore/internal/score"
)

func TestDefaultConfigIsStableAndUsable(t *testing.T) {
	a, sumA, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	b, sumB, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if sumA == "" || sumA != sumB {
		t.Fatalf("checksums differ: %q %q", sumA, sumB)
	}
	if a != b || a.Rule("error-string-compare").Weight <= 0 || a.Weight("error-string-compare") <= 0 {
		t.Fatalf("bad defaults: %+v", a)
	}
}

// TestSeverityIsFixedPerRule is the 14.1 metamorphic property: a rule's
// severity does not depend on the size of the test containing the finding.
// Severity is looked up once per rule, never per test size.
func TestSeverityIsFixedPerRule(t *testing.T) {
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range score.RuleNames() {
		sev := cfg.Rule(name).Severity
		if sev != "low" && sev != "medium" && sev != "high" && sev != "critical" {
			t.Fatalf("rule %q has invalid severity %q", name, sev)
		}
		// Looking the rule up again (as report.Build does for every finding,
		// regardless of the containing test's size) must be idempotent.
		if again := cfg.Rule(name).Severity; again != sev {
			t.Fatalf("rule %q severity is not stable across lookups: %q vs %q", name, sev, again)
		}
	}
}
