package score

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"math"
	"os"

	"gopkg.in/yaml.v3"
)

//go:embed default.yaml
var defaultYAML []byte

const (
	StatusCalibrated    = "calibrated"
	StatusProvisional   = "provisional"
	StatusInformational = "informational"
)

type Config struct {
	Rules               Rules               `yaml:"rules"`
	SeverityMultipliers SeverityMultipliers `yaml:"severityMultipliers"`
	Aggregation         Aggregation         `yaml:"aggregation"`
	Thresholds          Thresholds          `yaml:"thresholds"`
	Targets             Targets             `yaml:"targets"`
	CategoryWeights     CategoryWeights     `yaml:"categoryWeights"`
	Overall             OverallCurve        `yaml:"overall"`
	Anchors             Anchors             `yaml:"anchors"`
}

// CategoryWeights weights the five categories when they are collapsed into the
// single overall score (a weighted power mean, see OverallBase). Unlike the
// anchors and the overall curve, these are NOT resolved from a corpus: importance
// (how much a weak dimension should hurt) cannot be measured from the calibration
// corpus, which has no real-world failure outcomes. They are an explicit,
// documented editorial prior — inspectable and editable here — not a measurement.
// The overall curve is re-anchored (bad->35, clean->95) on top of whatever
// weights are set, so changing a weight still requires `testscore calibrate`.
type CategoryWeights struct {
	Coupling    float64 `yaml:"coupling"`
	Fragility   float64 `yaml:"fragility"`
	Legibility  float64 `yaml:"legibility"`
	Determinism float64 `yaml:"determinism"`
	Pyramid     float64 `yaml:"pyramid"`
}

// Vector returns the weights in canonical category-index order.
func (w CategoryWeights) Vector() [categoryCount]float64 {
	return [categoryCount]float64{w.Coupling, w.Fragility, w.Legibility, w.Determinism, w.Pyramid}
}

// OverallCurve parameterises the logistic (S) curve that collapses the five
// published category scores into the single 1–100 overall score. The category
// base (a worst-dominating power mean, see OverallScore) is mapped through
// 100/(1+exp(-Steepness*(base-Midpoint))). Midpoint and Steepness are resolved
// by `testscore calibrate` so the bad corpus base lands at ~35 and the clean
// corpus base at ~95 — never hand-tuned. See ResolveOverall.
type OverallCurve struct {
	Midpoint  float64 `yaml:"midpoint" json:"midpoint"`
	Steepness float64 `yaml:"steepness" json:"steepness"`
}

// Anchor is the affine transform published = A*raw + B for one category,
// resolved from two anchor corpora (a bad corpus at ~35 and a clean corpus at
// ~95). See ResolveAnchor and the testscore calibrate command.
type Anchor struct {
	A float64 `yaml:"a" json:"a"`
	B float64 `yaml:"b" json:"b"`
}

type Anchors struct {
	Coupling    Anchor `yaml:"coupling" json:"coupling"`
	Fragility   Anchor `yaml:"fragility" json:"fragility"`
	Legibility  Anchor `yaml:"legibility" json:"legibility"`
	Determinism Anchor `yaml:"determinism" json:"determinism"`
	Pyramid     Anchor `yaml:"pyramid" json:"pyramid"`
}

// Rules uses fixed fields so configuration remains typed and comparable while
// still producing the rule-keyed YAML described by the public format.
type Rules struct {
	InteractionRatio    Rule `yaml:"interaction-ratio"`
	ErrorStringCompare  Rule `yaml:"error-string-compare"`
	AssertionHelper     Rule `yaml:"assertion-helper"`
	SleepInTest         Rule `yaml:"sleep-in-test"`
	NarrowLarge         Rule `yaml:"narrow-large"`
	IntentMismatch      Rule `yaml:"intent-mismatch"`
	PhantomSkip         Rule `yaml:"phantom-skip"`
	OversizedSetup      Rule `yaml:"oversized-setup"`
	DeepEqualAssert     Rule `yaml:"deepequal-assert"`
	HelperMissingMarker Rule `yaml:"helper-missing-marker"`
	MockLogic           Rule `yaml:"mock-logic"`
}

type Rule struct {
	Weight           float64 `yaml:"weight"`
	Cap              float64 `yaml:"cap"`
	Status           string  `yaml:"status"`
	Precision        float64 `yaml:"precision"`
	Support          int     `yaml:"support"`
	ReferenceDensity float64 `yaml:"referenceDensity"`
	RecallSynthetic  float64 `yaml:"recallSynthetic"`
	// Severity is the fixed severity ("low"|"medium"|"high"|"critical") for
	// every finding of this rule, regardless of the size of the test that
	// contains it. Severity used to be derived from test size, so the same
	// rule scored differently depending on where it appeared.
	Severity string `yaml:"severity"`
}

type SeverityMultipliers struct {
	Low      float64 `yaml:"low"`
	Medium   float64 `yaml:"medium"`
	High     float64 `yaml:"high"`
	Critical float64 `yaml:"critical"`
}

type Aggregation struct {
	PackageWeight string `yaml:"packageWeight"`
	RepeatCurve   string `yaml:"repeatCurve"`
	// PresenceFloor is the minimum fraction of a finding's weight*severity that
	// always applies, regardless of how diluted its density is within the
	// package (see PackageScores in calculate.go). It guards against a real
	// defect being diluted to near-zero cost by adding clean tests to the same
	// package — a different axis from ModuleScores' power mean, which guards
	// against dilution across packages in the module.
	PresenceFloor float64 `yaml:"presenceFloor"`
	ModuleMean    string  `yaml:"moduleMean"`
	PyramidAlpha  float64 `yaml:"pyramidAlpha"`
	// MockMidpoint and MockSteepness parameterise the logistic (S) curve of the
	// informational mock-usage dimension: penalty(n) = 100/(1+exp(-k*(n-n0))),
	// where n is a test's MockExpectations count, n0 = MockMidpoint (the count at
	// which a test is "half" mock-driven — a small tolerance for a couple of
	// expectations) and k = MockSteepness. Unlike the concave log2 used by the
	// scored rules, the S is flat-low for a few mocks, ramps through the middle,
	// and saturates: a test with 20 vs 50 expectations is equally mock-driven.
	MockMidpoint  float64 `yaml:"mockMidpoint"`
	MockSteepness float64 `yaml:"mockSteepness"`
	// MockLogicWeight multiplies a test's logic-bearing expectation closures
	// (MockLogicBlocks) when forming the effective count fed to the S curve, so a
	// mock that reimplements production behavior counts far more than a plain
	// canned stub. effective = MockExpectations + (MockLogicWeight-1)*MockLogicBlocks.
	MockLogicWeight float64 `yaml:"mockLogicWeight"`
}

type Thresholds struct {
	InteractionRatio float64 `yaml:"interactionRatio"`
	SetupLOC         int     `yaml:"setupLOC"`
}
type Targets struct {
	SmallNarrow float64 `yaml:"smallNarrow"`
	Medium      float64 `yaml:"medium"`
	LargeBroad  float64 `yaml:"largeBroad"`
}

func Load(path string) (Config, string, error) {
	b := defaultYAML
	if path != "" {
		var err error
		b, err = os.ReadFile(path)
		if err != nil {
			return Config{}, "", err
		}
	}
	var cfg Config
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return Config{}, "", fmt.Errorf("parse scoring config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, "", err
	}
	sum := sha256.Sum256(b)
	return cfg, hex.EncodeToString(sum[:]), nil
}

func (c Config) validate() error {
	if c.Thresholds.InteractionRatio < 0 {
		return fmt.Errorf("interactionRatio threshold must be non-negative")
	}
	if c.Aggregation.PresenceFloor < 0 || c.Aggregation.PresenceFloor > 1 {
		return fmt.Errorf("presenceFloor must be between 0 and 1")
	}
	if c.Aggregation.PackageWeight != "sqrt-tests" || c.Aggregation.RepeatCurve != "log2" {
		return fmt.Errorf("unsupported aggregation configuration")
	}
	if c.Aggregation.ModuleMean != "power-neg2" {
		return fmt.Errorf("unsupported moduleMean %q", c.Aggregation.ModuleMean)
	}
	if c.Aggregation.PyramidAlpha < 0 || c.Aggregation.PyramidAlpha > 1 {
		return fmt.Errorf("pyramidAlpha must be between 0 and 1")
	}
	if c.Aggregation.MockMidpoint < 0 || c.Aggregation.MockSteepness <= 0 {
		return fmt.Errorf("mockMidpoint must be >= 0 and mockSteepness > 0")
	}
	if c.Aggregation.MockLogicWeight < 1 {
		return fmt.Errorf("mockLogicWeight must be >= 1")
	}
	if c.Overall.Steepness <= 0 {
		return fmt.Errorf("overall.steepness must be > 0")
	}
	for i, w := range c.CategoryWeights.Vector() {
		if w <= 0 {
			return fmt.Errorf("categoryWeights[%d] must be > 0", i)
		}
	}
	for name, an := range map[string]Anchor{
		"coupling": c.Anchors.Coupling, "fragility": c.Anchors.Fragility, "legibility": c.Anchors.Legibility,
		"determinism": c.Anchors.Determinism, "pyramid": c.Anchors.Pyramid,
	} {
		if math.IsNaN(an.A) || math.IsInf(an.A, 0) || math.IsNaN(an.B) || math.IsInf(an.B, 0) {
			return fmt.Errorf("anchor %q has non-finite coefficient", name)
		}
	}
	if c.SeverityMultipliers.Low < 0 || c.SeverityMultipliers.Medium < 0 || c.SeverityMultipliers.High < 0 || c.SeverityMultipliers.Critical < 0 {
		return fmt.Errorf("severity multipliers must be non-negative")
	}
	for _, name := range RuleNames() {
		r := c.Rule(name)
		if r.Weight < 0 || r.Cap < 0 || r.ReferenceDensity <= 0 || r.Precision < 0 || r.Precision > 1 || r.Support < 0 {
			return fmt.Errorf("invalid calibration for rule %q", name)
		}
		if r.RecallSynthetic < 0 || r.RecallSynthetic > 1 {
			return fmt.Errorf("invalid recallSynthetic for rule %q", name)
		}
		if !validSeverity(r.Severity) {
			return fmt.Errorf("invalid severity %q for rule %q", r.Severity, name)
		}
		if r.Status != StatusCalibrated && r.Status != StatusProvisional && r.Status != StatusInformational {
			return fmt.Errorf("invalid status %q for rule %q", r.Status, name)
		}
		if r.Status == StatusCalibrated && r.Precision < .9 {
			return fmt.Errorf("calibrated rule %q has precision below 0.90", name)
		}
		if r.Status == StatusProvisional && (r.Precision < .7 || r.Precision >= .9) {
			return fmt.Errorf("provisional rule %q must have precision in [0.70, 0.90)", name)
		}
		// mock-logic is a deliberate exception to the 30-case support floor:
		// promoted to a scoring coupling rule at support 19 distinct hand-audited
		// sites (temporal 9, gomock 3, dapr 3, authelia 2, jaeger 1, corpus seed 1;
		// precision 1.0), just short of 30, by explicit maintainer decision on
		// 2026-07-07 to break coupling's mono-rule ceiling. Documented in
		// calibration-plan.md; the floor still applies to every other rule.
		minSupport := 30
		if name == "mock-logic" {
			minSupport = 19
		}
		if r.Status != StatusInformational && r.Support < minSupport {
			return fmt.Errorf("scoring rule %q has insufficient support: %d (minimum %d)", name, r.Support, minSupport)
		}
	}
	return nil
}

func RuleNames() []string {
	return []string{"interaction-ratio", "error-string-compare", "assertion-helper", "sleep-in-test", "narrow-large", "intent-mismatch", "phantom-skip", "oversized-setup", "deepequal-assert", "helper-missing-marker", "mock-logic"}
}

func (c Config) Rule(name string) Rule {
	switch name {
	case "interaction-ratio":
		return c.Rules.InteractionRatio
	case "error-string-compare":
		return c.Rules.ErrorStringCompare
	case "assertion-helper":
		return c.Rules.AssertionHelper
	case "sleep-in-test":
		return c.Rules.SleepInTest
	case "narrow-large":
		return c.Rules.NarrowLarge
	case "intent-mismatch":
		return c.Rules.IntentMismatch
	case "phantom-skip":
		return c.Rules.PhantomSkip
	case "oversized-setup":
		return c.Rules.OversizedSetup
	case "deepequal-assert":
		return c.Rules.DeepEqualAssert
	case "helper-missing-marker":
		return c.Rules.HelperMissingMarker
	case "mock-logic":
		return c.Rules.MockLogic
	default:
		return Rule{Status: StatusInformational, ReferenceDensity: 1}
	}
}

func (c Config) Weight(rule string) float64 {
	r := c.Rule(rule)
	if r.Status == StatusInformational {
		return 0
	}
	if r.Status == StatusProvisional {
		return r.Weight * .5
	}
	return r.Weight
}

func (c Config) SeverityMultiplier(severity string) float64 {
	switch severity {
	case "low":
		return c.SeverityMultipliers.Low
	case "high":
		return c.SeverityMultipliers.High
	case "critical":
		return c.SeverityMultipliers.Critical
	default:
		return c.SeverityMultipliers.Medium
	}
}

func validSeverity(s string) bool {
	return s == "low" || s == "medium" || s == "high" || s == "critical"
}
