package model

// Finding is one canonically ordered rule violation.
type Finding struct {
	Rule        string `json:"rule"`
	Severity    string `json:"severity"`
	PkgPath     string `json:"pkgPath"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	TestName    string `json:"testName"`
	Message     string `json:"message"`
	Fingerprint string `json:"fingerprint"`
}

// Scores contains the five currently implemented scoring categories. Fixed
// fields keep the JSON representation canonical.
type Scores struct {
	Coupling    float64 `json:"coupling"`
	Fragility   float64 `json:"fragility"`
	Legibility  float64 `json:"legibility"`
	Determinism float64 `json:"determinism"`
	Pyramid     float64 `json:"pyramid"`
}

// Report is the stable public output of the deterministic engine.
type Report struct {
	ToolVersion    string    `json:"toolVersion"`
	GoVersion      string    `json:"goVersion"`
	ConfigChecksum string    `json:"configChecksum"`
	Scores         Scores    `json:"scores"`
	Findings       []Finding `json:"findings"`
	Matrix         Matrix    `json:"matrix"`
}
