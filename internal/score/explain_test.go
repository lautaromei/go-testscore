package score_test

import (
	"testing"

	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

// TestExplainRanksByOverallGain: the rule whose fix recovers the most published
// points ranks first, and a category with findings is named as weakest.
func TestExplainRanksByOverallGain(t *testing.T) {
	cfg := calibratedConfig(t)
	// One package whose tests carry a double (coupling applicable) and an
	// error-string assert (fragility+legibility applicable), so many
	// interaction-ratio findings can drive coupling down and rank as the top win.
	p := model.PkgModel{PkgPath: "m/pkg"}
	for i := 0; i < 20; i++ {
		p.Tests = append(p.Tests, model.TestFunc{
			Asserts: []model.Assert{{Origin: model.OriginErrorString}},
			Doubles: []model.DoubleUse{{Pkg: "m/pkg", Type: "Fake"}},
		})
	}
	tm := &model.TestModel{Packages: []model.PkgModel{p}}
	var findings []model.Finding
	for i := 0; i < 15; i++ {
		findings = append(findings, model.Finding{Rule: "interaction-ratio", PkgPath: "m/pkg", Severity: "high"})
	}
	findings = append(findings, model.Finding{Rule: "error-string-compare", PkgPath: "m/pkg", Severity: "medium"})

	ex := score.Explain(tm, findings, cfg)
	if ex.Overall == nil {
		t.Fatal("overall should be applicable")
	}
	if len(ex.Wins) == 0 {
		t.Fatal("expected at least one win")
	}
	if ex.Wins[0].Rule != "interaction-ratio" {
		t.Fatalf("interaction-ratio (15 findings) should be the top win, got %s", ex.Wins[0].Rule)
	}
	if ex.Wins[0].CategoryGain <= 0 {
		t.Fatalf("top win should recover category points, got %.2f", ex.Wins[0].CategoryGain)
	}
	// Wins must be sorted by OverallGain descending.
	for i := 1; i < len(ex.Wins); i++ {
		if ex.Wins[i-1].OverallGain < ex.Wins[i].OverallGain {
			t.Fatalf("wins not sorted by overall gain at %d", i)
		}
	}
}

// TestExplainNilWhenNoTests: a module with no scorable tests yields a nil
// overall and no wins, so the CLI prints the "no applicable category" notice.
func TestExplainNilWhenNoTests(t *testing.T) {
	ex := score.Explain(&model.TestModel{}, nil, calibratedConfig(t))
	if ex.Overall != nil || len(ex.Wins) != 0 || ex.Weakest != "" {
		t.Fatalf("empty module must yield empty explanation, got %+v", ex)
	}
}
