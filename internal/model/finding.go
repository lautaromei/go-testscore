package model

// Finding is one canonically ordered rule violation.
type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	PkgPath  string `json:"pkgPath"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	TestName string `json:"testName"`
	// Size is the size (small|medium|large) of the containing test. It is
	// informational only: severity is fixed per rule and does not depend on it.
	Size        string `json:"size"`
	Message     string `json:"message"`
	Fingerprint string `json:"fingerprint"`
}

// Scores contains the five currently implemented scoring categories. A category
// without an observable precondition in the analyzed tests is inapplicable: its
// pointer is nil and encoding/json emits null, so an absent signal never reads
// as a perfect score. A nil pointer round-trips to null (and back) through the
// --baseline flag; a real score of 0 stays 0.
type Scores struct {
	Coupling    *float64 `json:"coupling"`
	Fragility   *float64 `json:"fragility"`
	Legibility  *float64 `json:"legibility"`
	Determinism *float64 `json:"determinism"`
	Pyramid     *float64 `json:"pyramid"`
}

// WorstPackage records which package drove a category's module score and the
// value it contributed, so the power-mean aggregation stays explainable.
type WorstPackage struct {
	Path  string  `json:"path"`
	Score float64 `json:"score"`
}

type WorstPackages struct {
	Coupling    WorstPackage `json:"coupling"`
	Fragility   WorstPackage `json:"fragility"`
	Legibility  WorstPackage `json:"legibility"`
	Determinism WorstPackage `json:"determinism"`
	Pyramid     WorstPackage `json:"pyramid"`
}

type Confidence struct {
	Level              string `json:"level"`
	CalibratedRules    int    `json:"calibratedRules"`
	ProvisionalRules   int    `json:"provisionalRules"`
	InformationalRules int    `json:"informationalRules"`
	ReviewedFindings   int    `json:"reviewedFindings"`
}

// Report is the stable public output of the deterministic engine.
type Report struct {
	ToolVersion    string `json:"toolVersion"`
	GoVersion      string `json:"goVersion"`
	ConfigChecksum string `json:"configChecksum"`
	Scores         Scores `json:"scores"`
	// Overall is the single 1–100 module score: the worst-dominating power mean
	// of the applicable published categories mapped through the calibrated
	// logistic (see score.OverallScore). null when no category is applicable.
	Overall       *float64      `json:"overall"`
	WorstPackages WorstPackages `json:"worstPackages"`
	Confidence    Confidence    `json:"confidence"`
	// MockUsage is the informational mock-usage dimension (0-100, null when no
	// test sets up any interaction expectation). It is not one of the calibrated
	// categories: a proxy count mapped through a logistic curve, surfaced for the
	// reader without perturbing the anchored scores.
	MockUsage *float64 `json:"mockUsage"`
	// MockLogicBlocks is the module-wide count of logic-bearing expectation
	// closures (mocks that reimplement production behavior). Surfaced alongside
	// MockUsage because it is the graver, more actionable half of the signal.
	MockLogicBlocks int       `json:"mockLogicBlocks"`
	Findings        []Finding `json:"findings"`
	Matrix          Matrix    `json:"matrix"`
}
