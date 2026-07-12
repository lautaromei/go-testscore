package score_test

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

func calibratedConfig(t *testing.T) score.Config {
	t.Helper()
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	r := cfg.Rules.ErrorStringCompare
	r.Status, r.Precision, r.Weight, r.Cap, r.ReferenceDensity = score.StatusCalibrated, .95, 10, 100, .1
	cfg.Rules.ErrorStringCompare = r
	return cfg
}

// val dereferences an applicable (non-nil) category score, failing the test if
// the category is nil (inapplicable) where a value was expected.
func val(t *testing.T, p *float64) float64 {
	t.Helper()
	if p == nil {
		t.Fatal("category is nil (inapplicable) but a score was expected")
	}
	return *p
}

// pkg builds a synthetic package whose tests carry an error-string assert, which
// makes both fragility and legibility applicable (legibility only needs any
// assert). These aggregation-property tests then exercise scoring rather than
// the 14.6 applicability gate, which is covered by TestApplicability*. The
// assert does not affect penalties, only applicability.
func pkg(name string, tests int) model.PkgModel {
	p := model.PkgModel{PkgPath: name}
	for i := 0; i < tests; i++ {
		p.Tests = append(p.Tests, model.TestFunc{
			Asserts: []model.Assert{{Origin: model.OriginErrorString}},
		})
	}
	return p
}

func finding(pkg, severity string) model.Finding {
	return model.Finding{Rule: "error-string-compare", PkgPath: pkg, Severity: severity}
}

func couplingFinding(pkg string) model.Finding {
	return model.Finding{Rule: "interaction-ratio", PkgPath: pkg, Severity: "high"}
}

// TestApplicabilityRequiresEvidence: a package with tests but no observable
// precondition emits null (nil pointer), not a perfect score, for coupling,
// fragility and legibility. Determinism and pyramid apply to any test.
func TestApplicabilityRequiresEvidence(t *testing.T) {
	cfg := calibratedConfig(t)
	bare := model.PkgModel{PkgPath: "bare", Tests: []model.TestFunc{{}}}
	s := score.PackageScores(bare, nil, cfg)
	if s.Coupling != nil || s.Fragility != nil || s.Legibility != nil {
		t.Fatalf("coupling/fragility/legibility must be nil without evidence: %v %v %v", s.Coupling, s.Fragility, s.Legibility)
	}
	if s.Determinism == nil || s.Pyramid == nil {
		t.Fatal("determinism/pyramid must apply when tests exist")
	}
}

// TestModuleWithoutTestsIsAllNull: a module whose packages have no tests scores
// every category null (replaces the old {100,...}).
func TestModuleWithoutTestsIsAllNull(t *testing.T) {
	cfg := calibratedConfig(t)
	s, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{{PkgPath: "empty"}}}, nil, cfg)
	if s.Coupling != nil || s.Fragility != nil || s.Legibility != nil || s.Determinism != nil || s.Pyramid != nil {
		t.Fatalf("all categories must be nil in a module without tests: %+v", s)
	}
}

// TestNoDoublesDoesNotInflateModuleCoupling: a package without doubles is
// inapplicable for coupling and is excluded from the module aggregate, so it
// cannot pull the affected package's coupling up toward 100.
func TestNoDoublesDoesNotInflateModuleCoupling(t *testing.T) {
	cfg := calibratedConfig(t)
	affected := model.PkgModel{PkgPath: "affected", Tests: []model.TestFunc{{Doubles: []model.DoubleUse{{Pkg: "x", Type: "Y"}}}}}
	noDoubles := model.PkgModel{PkgPath: "nodoubles", Tests: []model.TestFunc{{}, {}, {}}}
	fs := []model.Finding{couplingFinding("affected"), couplingFinding("affected")}
	pkgCoupling := val(t, score.PackageScores(affected, fs, cfg).Coupling)
	mod, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{affected, noDoubles}}, fs, cfg)
	if mod.Coupling == nil {
		t.Fatal("coupling should be applicable: affected has doubles")
	}
	if *mod.Coupling != pkgCoupling {
		t.Fatalf("no-doubles package inflated module coupling: module=%.3f affected=%.3f", *mod.Coupling, pkgCoupling)
	}
}

func TestInformationalRuleDoesNotScore(t *testing.T) {
	cfg := calibratedConfig(t)
	r := cfg.Rules.ErrorStringCompare
	r.Status = score.StatusInformational
	r.Precision = .2
	cfg.Rules.ErrorStringCompare = r
	got := score.PackageScores(pkg("p", 1), []model.Finding{finding("p", "high")}, cfg)
	if v := val(t, got.Fragility); v != 100 {
		t.Fatalf("informational rule changed score: %v", v)
	}
}

func TestSeverityAndRepeatCurve(t *testing.T) {
	cfg := calibratedConfig(t)
	// Saturate the density factor for both 1 and 3 findings so this property
	// isolates the (sublinear) log2 repeat curve; density discrimination is
	// exercised separately in TestDensityDiscriminates.
	r := cfg.Rules.ErrorStringCompare
	r.ReferenceDensity = .01
	cfg.Rules.ErrorStringCompare = r
	p := pkg("p", 10)
	medium := val(t, score.PackageScores(p, []model.Finding{finding("p", "medium")}, cfg).Fragility)
	high := val(t, score.PackageScores(p, []model.Finding{finding("p", "high")}, cfg).Fragility)
	if high >= medium {
		t.Fatalf("high severity %v did not penalize more than medium %v", high, medium)
	}
	onePenalty := 100 - medium
	three := val(t, score.PackageScores(p, []model.Finding{finding("p", "medium"), finding("p", "medium"), finding("p", "medium")}, cfg).Fragility)
	if threePenalty := 100 - three; threePenalty >= 3*onePenalty {
		t.Fatalf("repeat penalty is not sublinear: one=%v three=%v", onePenalty, threePenalty)
	}
}

func TestCleanPackageCannotImproveAffectedPackage(t *testing.T) {
	cfg := calibratedConfig(t)
	a := pkg("a", 1)
	fs := []model.Finding{finding("a", "medium")}
	only, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{a}}, fs, cfg)
	withClean, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{a, pkg("clean", 100)}}, fs, cfg)
	onlyFrag := val(t, only.Fragility)
	if val(t, score.PackageScores(a, fs, cfg).Fragility) != onlyFrag {
		t.Fatal("single-package aggregation changed package score")
	}
	if val(t, withClean.Fragility) <= onlyFrag {
		t.Fatalf("clean package should be represented in module aggregate: only=%v with=%v", onlyFrag, val(t, withClean.Fragility))
	}
	// Most importantly, package a itself is invariant; aggregation never feeds
	// module test counts back into its penalty.
	if got := val(t, score.PackageScores(a, fs, cfg).Fragility); got != onlyFrag {
		t.Fatalf("affected package changed: %v", got)
	}
}

func manyFindings(pkg, severity string, n int) []model.Finding {
	fs := make([]model.Finding, n)
	for i := range fs {
		fs[i] = finding(pkg, severity)
	}
	return fs
}

// TestRepeatMonotonicUpToFour: duplicating a rule's findings strictly lowers the
// category by at least N points across four consecutive doublings (1→2→4→8→16).
func TestRepeatMonotonicUpToFour(t *testing.T) {
	cfg := calibratedConfig(t)
	r := cfg.Rules.ErrorStringCompare
	r.Cap, r.ReferenceDensity = 1000, .02 // cap out of the way to test the raw curve
	cfg.Rules.ErrorStringCompare = r
	p := pkg("p", 64)
	const minGap = 2.0
	prev := -1.0
	for _, count := range []int{1, 2, 4, 8, 16} {
		penalty := 100 - val(t, score.PackageScores(p, manyFindings("p", "medium", count), cfg).Fragility)
		if prev >= 0 && penalty < prev+minGap {
			t.Fatalf("count=%d penalty %.3f did not exceed previous %.3f by %.1f", count, penalty, prev, minGap)
		}
		prev = penalty
	}
}

// TestDensityDiscriminates: same finding count, a package at 2× the reference
// density scores perceptibly worse than one at 1×.
func TestDensityDiscriminates(t *testing.T) {
	cfg := calibratedConfig(t)
	r := cfg.Rules.ErrorStringCompare
	r.Cap, r.ReferenceDensity = 1000, .02
	cfg.Rules.ErrorStringCompare = r
	fs := manyFindings("p", "medium", 4)
	dense := val(t, score.PackageScores(pkg("p", 100), fs, cfg).Fragility)  // density 0.04 = 2×ref
	sparse := val(t, score.PackageScores(pkg("p", 200), fs, cfg).Fragility) // density 0.02 = 1×ref
	if dense >= sparse-1 {
		t.Fatalf("2× density %.2f not perceptibly worse than 1× density %.2f", dense, sparse)
	}
}

// TestAbsoluteFloorSurvivesDilution: a single fixed finding cannot be diluted
// below PresenceFloor's absolute cost by adding arbitrarily many clean tests to
// the same package. As tests grows without bound, density -> 0 so the raw
// penalty converges to weight*sevMult*PresenceFloor*repeatFactor — a value with
// no dependency on tests — and must never fall below it (within float
// tolerance) at any test count.
func TestAbsoluteFloorSurvivesDilution(t *testing.T) {
	cfg := calibratedConfig(t)
	r := cfg.Rules.ErrorStringCompare
	r.Cap, r.ReferenceDensity = 1000, .02
	cfg.Rules.ErrorStringCompare = r
	fs := []model.Finding{finding("p", "critical")}

	weight := cfg.Weight("error-string-compare")
	repeatFactor := math.Log2(2) // count=1
	floor := weight * cfg.SeverityMultiplier("critical") * cfg.Aggregation.PresenceFloor * repeatFactor

	const tol = 1e-6
	for _, tests := range []int{1, 100, 100_000} {
		penalty := 100 - val(t, score.PackageScores(pkg("p", tests), fs, cfg).Fragility)
		if penalty < floor-tol {
			t.Fatalf("tests=%d penalty %.6f fell below the absolute floor %.6f", tests, penalty, floor)
		}
	}

	converged := 100 - val(t, score.PackageScores(pkg("p", 100_000), fs, cfg).Fragility)
	if math.Abs(converged-floor) > 0.01 {
		t.Fatalf("penalty at tests=100000 (%.6f) did not converge to the floor (%.6f)", converged, floor)
	}
}

// TestPowerMeanDilutesLessThanArithmetic: adding a clean package improves the
// module score strictly, but strictly less than a weighted arithmetic mean would.
func TestPowerMeanDilutesLessThanArithmetic(t *testing.T) {
	cfg := calibratedConfig(t)
	a := pkg("a", 1)
	fs := []model.Finding{finding("a", "high")}
	fa := val(t, score.PackageScores(a, fs, cfg).Fragility)
	only, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{a}}, fs, cfg)
	clean := pkg("clean", 100)
	withClean, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{a, clean}}, fs, cfg)
	onlyFrag := val(t, only.Fragility)
	if onlyFrag != fa {
		t.Fatalf("single-package power mean %.3f != package score %.3f", onlyFrag, fa)
	}
	wa, wc := 1.0, 10.0 // sqrt(1), sqrt(100)
	arith := (fa*wa + 100*wc) / (wa + wc)
	withFrag := val(t, withClean.Fragility)
	if withFrag <= onlyFrag {
		t.Fatalf("clean package did not improve module: only=%.3f with=%.3f", onlyFrag, withFrag)
	}
	if gain, arithGain := withFrag-onlyFrag, arith-onlyFrag; gain >= arithGain {
		t.Fatalf("power mean gain %.3f not strictly less than arithmetic gain %.3f", gain, arithGain)
	}
}

// TestModuleScaleInvariance is the v2 metamorphic property "equal density and
// distribution, different size, similar score" (and "duplicating tests and
// findings preserves the score"): scaling a module by replicating identical
// packages leaves the module score unchanged, because the power mean of equal
// values is that value regardless of how many there are.
func TestModuleScaleInvariance(t *testing.T) {
	cfg := calibratedConfig(t)
	fs1 := []model.Finding{finding("a", "medium"), finding("a", "medium")}
	one, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{pkg("a", 4)}}, fs1, cfg)

	var pkgs []model.PkgModel
	var fsN []model.Finding
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("a%d", i)
		pkgs = append(pkgs, pkg(name, 4))
		fsN = append(fsN, finding(name, "medium"), finding(name, "medium"))
	}
	many, _ := score.ModuleScores(&model.TestModel{Packages: pkgs}, fsN, cfg)

	if got, want := val(t, many.Fragility), val(t, one.Fragility); got != want {
		t.Fatalf("scaling identical packages changed the module score: 1x=%.3f 4x=%.3f", want, got)
	}
}

func TestModuleAggregationIsOrderIndependent(t *testing.T) {
	cfg := calibratedConfig(t)
	a, b := pkg("a", 2), pkg("b", 8)
	fs := []model.Finding{finding("a", "medium")}
	x, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{a, b}}, fs, cfg)
	y, _ := score.ModuleScores(&model.TestModel{Packages: []model.PkgModel{b, a}}, fs, cfg)
	// model.Scores holds pointers; == would compare addresses, so compare values.
	if !reflect.DeepEqual(x, y) {
		t.Fatalf("package order changed score: %+v != %+v", x, y)
	}
}

// TestMockUsageScore covers the informational mock-usage dimension: nil when no
// test sets up an expectation, monotonic decrease as expectation counts grow,
// and pen(0)=0 so a mock-free suite scores a clean 100.
func TestMockUsageScore(t *testing.T) {
	cfg := calibratedConfig(t)
	tf := func(n int) model.TestFunc { return model.TestFunc{MockExpectations: n} }

	// No expectations anywhere -> nil (inapplicable, prints "–").
	none := &model.TestModel{Packages: []model.PkgModel{{PkgPath: "p", Tests: []model.TestFunc{tf(0), tf(0)}}}}
	if score.MockUsageScore(none, cfg) != nil {
		t.Fatalf("expected nil mock-usage when no expectations; got %v", *score.MockUsageScore(none, cfg))
	}

	// A wholly mock-free package with one clean test scores 100 (pen(0)=0), so a
	// single mock elsewhere does not falsely reduce it below the ceiling.
	clean := &model.TestModel{Packages: []model.PkgModel{{PkgPath: "p", Tests: []model.TestFunc{tf(1), tf(0), tf(0)}}}}
	light := val(t, score.MockUsageScore(clean, cfg))

	heavy := &model.TestModel{Packages: []model.PkgModel{{PkgPath: "p", Tests: []model.TestFunc{tf(30), tf(25), tf(40)}}}}
	heavyScore := val(t, score.MockUsageScore(heavy, cfg))

	if !(heavyScore < light) {
		t.Fatalf("heavier mock usage must score lower: light=%.1f heavy=%.1f", light, heavyScore)
	}
	if heavyScore > 15 {
		t.Fatalf("a suite of 25-40 expectations/test should saturate low; got %.1f", heavyScore)
	}
	if light < 90 {
		t.Fatalf("a near-clean suite (one single-expectation test) should stay high; got %.1f", light)
	}

	// Logic-bearing closures weigh far more than the same count of plain stubs.
	logicMod := &model.TestModel{Packages: []model.PkgModel{{PkgPath: "p", Tests: []model.TestFunc{{MockExpectations: 4, MockLogicBlocks: 4}}}}}
	plainMod := &model.TestModel{Packages: []model.PkgModel{{PkgPath: "p", Tests: []model.TestFunc{{MockExpectations: 4}}}}}
	if lg, pl := val(t, score.MockUsageScore(logicMod, cfg)), val(t, score.MockUsageScore(plainMod, cfg)); !(lg < pl) {
		t.Fatalf("logic-bearing mocks must score below plain stubs of equal count: logic=%.1f plain=%.1f", lg, pl)
	}
}
