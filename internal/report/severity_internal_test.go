package report_test

import (
	"path/filepath"
	"testing"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/report"
	"github.com/lautaromei/testscore/internal/score"
)

// TestSeverityIsFixedByRuleNotTestSize is the metamorphic property from
// calibration-plan.md 14.1: across a real corpus, every finding of a given
// rule must carry the same severity, regardless of which test (small,
// medium, or large) it was found in.
func TestSeverityIsFixedByRuleNotTestSize(t *testing.T) {
	root := moduleRoot(t)
	corpusDir := filepath.Join(root, "testdata", "calibration", "corpus")

	cfg, checksum, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio

	corpus, err := load.Load(corpusDir, "./...")
	if err != nil {
		t.Fatal(err)
	}
	tm, res, err := driver.Analyze(corpus, detect.All...)
	if err != nil {
		t.Fatal(err)
	}
	r := report.Build(corpus, tm, res, cfg, checksum)

	seen := map[string]string{}
	rulesWithMultipleSizes := 0
	sizesByRule := map[string]map[string]bool{}
	for _, f := range r.Findings {
		if want, ok := seen[f.Rule]; ok {
			if f.Severity != want {
				t.Fatalf("rule %q has inconsistent severity: %q vs %q (finding in test size %q)", f.Rule, want, f.Severity, f.Size)
			}
		} else {
			seen[f.Rule] = f.Severity
		}
		if sizesByRule[f.Rule] == nil {
			sizesByRule[f.Rule] = map[string]bool{}
		}
		sizesByRule[f.Rule][f.Size] = true
	}
	for rule, sizes := range sizesByRule {
		if len(sizes) > 1 {
			rulesWithMultipleSizes++
			_ = rule
		}
	}
	if rulesWithMultipleSizes == 0 {
		t.Fatal("fixture does not exercise the same rule across more than one test size; test would pass vacuously")
	}
}
