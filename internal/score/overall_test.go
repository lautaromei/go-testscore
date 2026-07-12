package score_test

import (
	"math"
	"testing"

	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

func f(v float64) *float64 { return &v }

// TestOverallBaseIsWorstDominating: the aggregate tracks the weakest category,
// not the arithmetic mean, so one broken category cannot be averaged away by
// strong ones.
func TestOverallBaseIsWorstDominating(t *testing.T) {
	w := [5]float64{1, 1, 1, 1, 1}
	strong := model.Scores{Coupling: f(95), Fragility: f(95), Legibility: f(95), Determinism: f(95), Pyramid: f(95)}
	oneWeak := model.Scores{Coupling: f(30), Fragility: f(95), Legibility: f(95), Determinism: f(95), Pyramid: f(95)}
	bs, _ := score.OverallBase(strong, w)
	bw, _ := score.OverallBase(oneWeak, w)
	if bw >= bs {
		t.Fatalf("one weak category should pull the base below the all-strong base: weak=%.1f strong=%.1f", bw, bs)
	}
	arithMean := (30.0 + 95*4) / 5
	if bw >= arithMean {
		t.Fatalf("base %.1f should sit below the arithmetic mean %.1f (worst-dominating)", bw, arithMean)
	}
}

// TestOverallBaseNilWhenNoCategory: a module with every category inapplicable
// yields ok=false, so the report emits null rather than a hollow number.
func TestOverallBaseNilWhenNoCategory(t *testing.T) {
	if _, ok := score.OverallBase(model.Scores{}, [5]float64{1, 1, 1, 1, 1}); ok {
		t.Fatal("all-nil scores must yield ok=false")
	}
}

// TestOverallScoreNilPropagates: OverallScore returns nil when no category is
// applicable.
func TestOverallScoreNilPropagates(t *testing.T) {
	cfg := calibratedConfig(t)
	if score.OverallScore(model.Scores{}, cfg) != nil {
		t.Fatal("OverallScore of all-nil scores must be nil")
	}
}

// TestResolveOverallRoundTrips: the resolved curve maps the two corpus bases
// back onto the ~35 / ~95 anchor targets it was solved from.
func TestResolveOverallRoundTrips(t *testing.T) {
	const baseBad, baseClean = 42.5, 96.2
	oc, ok := score.ResolveOverall(baseBad, baseClean)
	if !ok {
		t.Fatal("well-separated bases must resolve")
	}
	cfg := calibratedConfig(t)
	cfg.Overall = oc
	// A single-category Scores whose value equals the base isolates the S map.
	bad := score.OverallScore(model.Scores{Determinism: f(baseBad)}, cfg)
	clean := score.OverallScore(model.Scores{Determinism: f(baseClean)}, cfg)
	if bad == nil || math.Abs(*bad-35) > 0.5 {
		t.Fatalf("bad base should map to ~35, got %v", bad)
	}
	if clean == nil || math.Abs(*clean-95) > 0.5 {
		t.Fatalf("clean base should map to ~95, got %v", clean)
	}
}

// TestResolveOverallRejectsCloseBases: bases within the min spread are
// ill-conditioned and must not resolve.
func TestResolveOverallRejectsCloseBases(t *testing.T) {
	if _, ok := score.ResolveOverall(80, 82); ok {
		t.Fatal("bases 2 apart must be rejected as ill-conditioned")
	}
}

// TestOverallScoreMonotonic: a strictly better set of categories yields a
// strictly higher overall.
func TestOverallScoreMonotonic(t *testing.T) {
	cfg := calibratedConfig(t)
	lo := score.OverallScore(model.Scores{Coupling: f(60), Fragility: f(60), Legibility: f(60), Determinism: f(60), Pyramid: f(60)}, cfg)
	hi := score.OverallScore(model.Scores{Coupling: f(90), Fragility: f(90), Legibility: f(90), Determinism: f(90), Pyramid: f(90)}, cfg)
	if lo == nil || hi == nil || *hi <= *lo {
		t.Fatalf("higher categories must give a higher overall: lo=%v hi=%v", lo, hi)
	}
}
