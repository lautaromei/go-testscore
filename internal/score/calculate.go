package score

import (
	"math"

	"github.com/lautaromei/testscore/internal/model"
)

const categoryCount = 5

// PackageScores computes independently for one package. Findings from other
// packages cannot dilute or improve these values.
func PackageScores(pkg model.PkgModel, findings []model.Finding, cfg Config) model.Scores {
	penalties := [categoryCount]float64{}
	for _, ruleName := range RuleNames() {
		rule := cfg.Rule(ruleName)
		if rule.Status == StatusInformational {
			continue
		}
		count, severity := 0, "low"
		for _, f := range findings {
			if f.PkgPath == pkg.PkgPath && f.Rule == ruleName {
				count++
				if cfg.SeverityMultiplier(f.Severity) > cfg.SeverityMultiplier(severity) {
					severity = f.Severity
				}
			}
		}
		if count == 0 {
			continue
		}
		tests := len(pkg.Tests)
		if tests < 1 {
			tests = 1
		}
		density := float64(count) / float64(tests)
		densityFactor := math.Min(2, density/rule.ReferenceDensity)
		repeatFactor := math.Log2(1 + float64(count))
		weight := cfg.Weight(ruleName)
		// PresenceFloor is an absolute floor per finding, not a cross-package
		// dilution guard (that is ModuleScores' power mean, see 14.4): as
		// density -> 0 (tests growing without bound), densityFactor -> 0 and raw
		// converges to weight*sevMult*PresenceFloor*repeatFactor, a value with no
		// dependency on tests at all. Without this term a real defect (e.g. one
		// sleep-in-test) can be diluted arbitrarily close to zero cost simply by
		// adding more clean tests to the same package — see calibration-plan.md,
		// dilution entry, for the empirical repro and the corrected rationale.
		raw := weight * cfg.SeverityMultiplier(severity) * (cfg.Aggregation.PresenceFloor + (1-cfg.Aggregation.PresenceFloor)*densityFactor) * repeatFactor
		penalties[category(ruleName)] += math.Min(raw, rule.Cap)
	}
	return scoresFromPenalties(penalties, packageApplicability(pkg))
}

// packageApplicability derives, per category, whether the package carries an
// observable precondition for that category. It is evaluated on package
// structure, independently of findings: a package may use doubles yet have no
// interaction-ratio finding, and coupling is still applicable (a legitimate
// score of 100, not null). A category without its precondition marshals to null
// rather than a perfect 100, so an absent signal is never rewarded. Determinism
// and pyramid apply to any package with tests.
func packageApplicability(pkg model.PkgModel) [categoryCount]bool {
	hasTests := len(pkg.Tests) > 0
	var doubles, errAssert, hasAssert, deepEqual bool
	for _, t := range pkg.Tests {
		if len(t.Doubles) > 0 || t.MockExpectations > 0 {
			// Coupling applies when the package wires a test double OR sets up mock
			// expectations: a gomock/testify mock generated into a non-test `mocks`
			// package is not classified as an IsDouble (the Double analyzer only
			// inspects test code), yet a mock-logic finding there is real coupling
			// evidence and must be allowed to score, not marshalled to null.
			doubles = true
		}
		if len(t.Asserts) > 0 {
			hasAssert = true
		}
		for _, a := range t.Asserts {
			if a.Origin == model.OriginErrorString {
				errAssert = true
			}
		}
		if len(t.DeepEqualLines) > 0 {
			deepEqual = true
		}
	}
	return [categoryCount]bool{doubles, errAssert || deepEqual, hasAssert, hasTests, hasTests}
}

// moduleMeanExp is the fixed power-mean exponent (p = -2). A negative exponent
// makes the worst packages dominate, so clean packages cannot dilute a broken
// one. Scores are floored to epsilon before exponentiation to avoid 0^-2.
const (
	moduleMeanExp = -2.0
	scoreEpsilon  = 0.1
)

// ModuleScores aggregates package scores with a weighted power mean (p = -2)
// over sqrt(test count) weights, and reports the worst package per category.
// The pyramid category additionally blends in a module-level matrix component.
func ModuleScores(tm *model.TestModel, findings []model.Finding, cfg Config) (model.Scores, model.WorstPackages) {
	var weighted [categoryCount]float64
	var catWeight [categoryCount]float64
	worstScore := [categoryCount]float64{101, 101, 101, 101, 101}
	var worstPath [categoryCount]string
	for _, pkg := range tm.Packages {
		if len(pkg.Tests) == 0 {
			continue
		}
		w := math.Sqrt(float64(len(pkg.Tests)))
		v := scoreValues(PackageScores(pkg, findings, cfg))
		app := packageApplicability(pkg)
		for i := range weighted {
			if !app[i] {
				continue // an inapplicable category never enters the aggregate
			}
			s := math.Max(v[i], scoreEpsilon)
			weighted[i] += w * math.Pow(s, moduleMeanExp)
			catWeight[i] += w
			if v[i] < worstScore[i] {
				worstScore[i] = v[i]
				worstPath[i] = pkg.PkgPath
			}
		}
	}
	var agg [categoryCount]float64
	var applicable [categoryCount]bool
	for i := range agg {
		if catWeight[i] == 0 {
			continue // no applicable package in this category -> null
		}
		agg[i] = math.Pow(weighted[i]/catWeight[i], 1.0/moduleMeanExp)
		applicable[i] = true
	}
	// Pyramid blends its findings-based aggregate with a matrix-distance score;
	// it stays applicable whenever any package has tests.
	if applicable[4] {
		scoreMatrix := 100 * math.Max(0, 1-MatrixDistance(tm.Matrix, cfg.Targets)/200)
		alpha := cfg.Aggregation.PyramidAlpha
		agg[4] = alpha*agg[4] + (1-alpha)*scoreMatrix
	}
	worst := model.WorstPackages{
		Coupling:    model.WorstPackage{Path: worstPath[0], Score: roundScore(worstScore[0])},
		Fragility:   model.WorstPackage{Path: worstPath[1], Score: roundScore(worstScore[1])},
		Legibility:  model.WorstPackage{Path: worstPath[2], Score: roundScore(worstScore[2])},
		Determinism: model.WorstPackage{Path: worstPath[3], Score: roundScore(worstScore[3])},
		Pyramid:     model.WorstPackage{Path: worstPath[4], Score: roundScore(worstScore[4])},
	}
	return scoresFromValues(agg, applicable), worst
}

// MockUsageScore is the informational mock-usage dimension: 100 for a suite
// that never over-specifies interactions, dropping as tests accumulate
// expectation setups on module doubles. Each test's expectation count is mapped
// through the logistic (S) curve into a penalty, and the per-test scores are
// aggregated with the same worst-dominating power mean (p = -2) the categories
// use, so a handful of heavily mock-driven tests are not washed out by a large
// clean suite. Returns nil (marshals to null, prints "–") when no test in the
// module sets up any expectation: the dimension has no observable precondition,
// exactly like an inapplicable category.
//
// It is deliberately NOT one of the five calibrated categories: the signal is a
// proxy (a count of expectations, not a judgement that any single one duplicates
// production logic), so it is surfaced for the reader without perturbing the
// anchored scores. Promotion to a scored rule would require the usual labelled
// precision pass.
func MockUsageScore(tm *model.TestModel, cfg Config) *float64 {
	// logistic anchored so pen(0) = 0: a test with no expectations is clean, not
	// penalised by the curve's non-zero left tail; the (1-l0) divisor renormalises
	// so pen still saturates at 100 as the count grows.
	k, n0 := cfg.Aggregation.MockSteepness, cfg.Aggregation.MockMidpoint
	l0 := 1 / (1 + math.Exp(k*n0)) // logistic at n=0
	// effective count: plain canned stubs contribute lightly (mocking a boundary
	// is normal — "el expect no es tan grave"), logic-bearing closures heavily
	// (a mock that reimplements production behavior is the real smell). A plain
	// expectation weighs mockPlainWeight (< 1); a logic block weighs
	// MockLogicWeight (>> 1). plain = MockExpectations - MockLogicBlocks.
	const mockPlainWeight = 0.5
	testScore := func(t model.TestFunc) float64 {
		plain := float64(t.MockExpectations - t.MockLogicBlocks)
		n := mockPlainWeight*plain + cfg.Aggregation.MockLogicWeight*float64(t.MockLogicBlocks)
		l := 1 / (1 + math.Exp(-k*(n-n0)))
		return math.Max(100-100*(l-l0)/(1-l0), scoreEpsilon)
	}
	// Aggregate over ONLY the tests that use mocks: mock-usage answers "when this
	// suite reaches for a mock, how heavy is it", so mock-free tests are not part
	// of the question and must not dilute the answer toward 100. Per mock-using
	// package, the arithmetic mean of its mock tests' scores characterises its
	// typical mock load (not a worst-case gate, so it does not borrow
	// ModuleScores' worst-dominating power mean — one 77-mock test does not crash
	// the package); packages are then combined by a sqrt(mock-test-count) weight.
	// The separately reported logic-block count catches egregious individual
	// mocks regardless of where the average lands. nil when nothing mocks.
	var modSum, modWeight float64
	for _, pkg := range tm.Packages {
		var testSum float64
		mockTests := 0
		for _, t := range pkg.Tests {
			if t.MockExpectations == 0 && t.MockLogicBlocks == 0 {
				continue
			}
			testSum += testScore(t)
			mockTests++
		}
		if mockTests == 0 {
			continue
		}
		w := math.Sqrt(float64(mockTests))
		modSum += w * (testSum / float64(mockTests))
		modWeight += w
	}
	if modWeight == 0 {
		return nil
	}
	v := math.Round(math.Max(0, math.Min(100, modSum/modWeight)))
	return &v
}

// overallMeanExp is the power-mean exponent for collapsing the five categories
// into the single score. It is deliberately MORE negative than moduleMeanExp
// (-2, used to aggregate packages within a category): across only five
// dimensions the overall is meant to be sensitive to the worst one, not an
// average of them, so a single weak category (e.g. coupling stuck at 50 in a
// mock-heavy suite) drags the overall harder than package-level aggregation
// would. See the capa-1 damping analysis in calibration-plan.md.
const overallMeanExp = -4.0

// OverallBase is the worst-dominating weighted power mean (p = overallMeanExp)
// of the applicable (non-nil) published category scores, applied once across the
// five categories so one weak category pulls the aggregate down and cannot be
// averaged away by strong ones. Per-category weights let determinism/pyramid
// count for less than coupling/fragility (see CategoryWeights, a documented
// editorial prior). It returns ok=false when no category is applicable (a module
// with no observable precondition anywhere), so the caller emits null rather
// than a hollow number.
func OverallBase(s model.Scores, w [categoryCount]float64) (float64, bool) {
	v := scoreValues(s)
	app := [categoryCount]bool{s.Coupling != nil, s.Fragility != nil, s.Legibility != nil, s.Determinism != nil, s.Pyramid != nil}
	var sum, wsum float64
	for i := range v {
		if !app[i] {
			continue
		}
		sum += w[i] * math.Pow(math.Max(v[i], scoreEpsilon), overallMeanExp)
		wsum += w[i]
	}
	if wsum == 0 {
		return 0, false
	}
	return math.Pow(sum/wsum, 1.0/overallMeanExp), true
}

// OverallScore collapses the five published category scores into a single
// 1–100 score by mapping their worst-dominating base (OverallBase) through the
// calibrated logistic 100/(1+exp(-k*(base-m))). The S curve, anchored so the
// bad corpus lands at ~35 and the clean corpus at ~95 (see ResolveOverall),
// keeps middling suites off the ceiling that a plain mean would produce.
// Returns nil (marshals to null) when no category is applicable.
func OverallScore(s model.Scores, cfg Config) *float64 {
	base, ok := OverallBase(s, cfg.CategoryWeights.Vector())
	if !ok {
		return nil
	}
	k, m := cfg.Overall.Steepness, cfg.Overall.Midpoint
	v := clampScore(100 / (1 + math.Exp(-k*(base-m))))
	return &v
}

// ResolveOverall solves the logistic midpoint/steepness so the bad corpus base
// maps to anchorBad and the clean corpus base to anchorClean. It uses the logit
// of each target (k*(base-m) = ln(T/(100-T))); ok=false when the two bases are
// within anchorMinSpread (ill-conditioned, slope would blow up).
func ResolveOverall(baseBad, baseClean float64) (OverallCurve, bool) {
	if math.Abs(baseClean-baseBad) < anchorMinSpread {
		return OverallCurve{}, false
	}
	lb := math.Log(anchorBad / (100 - anchorBad))
	lc := math.Log(anchorClean / (100 - anchorClean))
	k := (lc - lb) / (baseClean - baseBad)
	m := baseBad - lb/k
	return OverallCurve{Midpoint: m, Steepness: k}, true
}

// MatrixDistance is the sum of absolute percentage-point deviations of the
// small/narrow, medium, and large/broad shares from their targets (range
// 0–200 points). It anchors both the pyramid matrix component and the PR gate.
func MatrixDistance(m model.Matrix, target Targets) float64 {
	total := m.Small.Narrow + m.Small.Medium + m.Small.Broad + m.Medium.Narrow + m.Medium.Medium + m.Medium.Broad + m.Large.Narrow + m.Large.Medium + m.Large.Broad
	if total == 0 {
		return 0
	}
	pct := func(n int) float64 { return float64(n) * 100 / float64(total) }
	medium := m.Medium.Narrow + m.Medium.Medium + m.Medium.Broad
	return absf(pct(m.Small.Narrow)-target.SmallNarrow) + absf(pct(medium)-target.Medium) + absf(pct(m.Large.Broad)-target.LargeBroad)
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// roundScore rounds to a whole number and clamps to [0,100]. A published score
// carries zero decimals: with support around 30 per rule, precision itself has
// a Wilson interval of roughly ±10 points, so a decimal place would be false
// precision the measurement does not have.
func roundScore(v float64) float64 {
	if v > 100 {
		return 0
	}
	return math.Max(0, math.Min(100, math.Round(v)))
}

// clampScore rounds to a whole number and clamps to [0,100]. Unlike roundScore
// it does NOT map >100 to 0 (roundScore's worst-package sentinel): a rescaled
// anchor value above 100 must saturate at 100, not vanish.
func clampScore(v float64) float64 {
	return math.Max(0, math.Min(100, math.Round(v)))
}

// anchorBad and anchorClean are the DEFAULT target published scores of the two
// anchor corpora: the seeded-violation corpus lands at ~35, a clean corpus at
// ~95. A category may override the bad target (see AnchorTargets in calibrate):
// legibility, a soft style axis whose worst realistic state (unmarked helpers,
// terse tables) is a mediocre suite rather than an outright failure, anchors its
// bad end higher so real low-hygiene repos are not crushed into single digits.
const (
	anchorBad   = 35.0
	anchorClean = 95.0
	// anchorMinSpread guards against an ill-conditioned slope when the two raw
	// anchor scores are too close (e.g. legibility's mono-rule ceiling leaves
	// bad and clean nearly equal): resolving would blow up A.
	anchorMinSpread = 5.0
)

// ResolveAnchor solves published = a*raw + b from the two anchor points
// (rawBad, targetBad) and (rawClean, targetClean). If the raw points are within
// anchorMinSpread the anchor is ill-conditioned; it returns ok=false so the
// caller keeps the existing coefficients instead of blowing up the slope.
func ResolveAnchor(rawBad, rawClean, targetBad, targetClean float64) (Anchor, bool) {
	if math.Abs(rawClean-rawBad) < anchorMinSpread {
		return Anchor{}, false
	}
	a := (targetClean - targetBad) / (rawClean - rawBad)
	b := targetBad - a*rawBad
	return Anchor{A: a, B: b}, true
}

// ApplyAnchors rescales each applicable (non-nil) category by its affine anchor,
// clamped to [0,100] and rounded to one decimal. Inapplicable categories stay
// nil: there is nothing to rescale.
func ApplyAnchors(s model.Scores, an Anchors) model.Scores {
	rescale := func(p *float64, a Anchor) *float64 {
		if p == nil {
			return nil
		}
		v := clampScore(a.A*(*p) + a.B)
		return &v
	}
	return model.Scores{
		Coupling:    rescale(s.Coupling, an.Coupling),
		Fragility:   rescale(s.Fragility, an.Fragility),
		Legibility:  rescale(s.Legibility, an.Legibility),
		Determinism: rescale(s.Determinism, an.Determinism),
		Pyramid:     rescale(s.Pyramid, an.Pyramid),
	}
}

func ConfidenceFor(cfg Config) model.Confidence {
	c := model.Confidence{}
	for _, name := range RuleNames() {
		r := cfg.Rule(name)
		c.ReviewedFindings += r.Support
		switch r.Status {
		case StatusCalibrated:
			c.CalibratedRules++
		case StatusProvisional:
			c.ProvisionalRules++
		default:
			c.InformationalRules++
		}
	}
	// Confidence is deliberately independent of the score. High requires every
	// scoring rule to be fully calibrated; medium allows provisional rules.
	if c.InformationalRules == 0 && c.ProvisionalRules == 0 {
		c.Level = "high"
	} else if c.CalibratedRules+c.ProvisionalRules > c.InformationalRules {
		c.Level = "medium"
	} else {
		c.Level = "low"
	}
	return c
}

func category(rule string) int {
	switch rule {
	case "interaction-ratio", "mock-logic":
		return 0
	case "error-string-compare", "deepequal-assert":
		return 1
	case "assertion-helper", "oversized-setup", "helper-missing-marker":
		return 2
	case "sleep-in-test":
		return 3
	default:
		return 4
	}
}
func scoresFromPenalties(p [categoryCount]float64, applicable [categoryCount]bool) model.Scores {
	for i := range p {
		p[i] = 100 - p[i]
	}
	return scoresFromValues(p, applicable)
}

// scoresFromValues builds the pointer-valued Scores: an inapplicable category
// is nil (marshals to JSON null); an applicable one points to its rounded,
// clamped value.
func scoresFromValues(v [categoryCount]float64, applicable [categoryCount]bool) model.Scores {
	ptr := func(i int) *float64 {
		if !applicable[i] {
			return nil
		}
		x := math.Max(0, math.Min(100, math.Round(v[i])))
		return &x
	}
	return model.Scores{Coupling: ptr(0), Fragility: ptr(1), Legibility: ptr(2), Determinism: ptr(3), Pyramid: ptr(4)}
}

// scoreValues dereferences the pointer scores; a nil (inapplicable) category
// reads as 0. Callers filter by applicability before using a category, so the 0
// is never aggregated.
func scoreValues(s model.Scores) [categoryCount]float64 {
	deref := func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	}
	return [categoryCount]float64{deref(s.Coupling), deref(s.Fragility), deref(s.Legibility), deref(s.Determinism), deref(s.Pyramid)}
}
