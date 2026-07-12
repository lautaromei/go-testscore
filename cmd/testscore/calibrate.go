package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

// validation band: the anchors, resolved from the bad (~35) and clean (~95)
// corpora, must map the validation sweep (stdlib plus the Fase 15.3 OSS
// corpus, when present) into this middling range. Outside it, the transform is
// rejected — coefficients are never hand-tuned to hit a target.
const (
	stdlibBandLow  = 60.0
	stdlibBandHigh = 85.0
)

var categoryNames = [5]string{"coupling", "fragility", "legibility", "determinism", "pyramid"}

// anchorBadTarget is the published score the bad corpus is anchored to, per
// category. Default 35 (an outright-bad suite). legibility overrides to 50: it is
// a soft style axis (unmarked helpers, terse table tests) whose raw scale barely
// dips below ~65 even for genuinely low-hygiene suites, so the default 35 target
// gives a slope steep enough to crush real repos (spf13/cobra raw ~68 -> 18,
// stdlib raw ~76 -> 37) into single/low digits. A higher bad target flattens the
// slope so mediocre legibility reads as mediocre, not as failure. Editorial prior,
// same family as categoryWeights — documented, not corpus-derived.
var anchorBadTarget = [5]float64{35, 35, 50, 35, 35}

const anchorCleanTarget = 95.0

// stdlibPatterns is the fixed validation sweep, matching TestCLIStandardLibrary.
var stdlibPatterns = []string{"encoding/json", "os", "testing", "net/http"}

// corpusSweep names one reference sweep: a directory (its own go.mod root) and
// the patterns to load within it.
type corpusSweep struct {
	name     string
	dir      string
	patterns []string
}

// ossCorpusSweeps returns the Fase 15.3 reference sweep: 3-5 real Go services
// (HTTP + storage + workers), frozen by commit hash and documented in
// calibration-plan.md, expected as sibling directories to the module root
// (../oss-corpus/<name>), exactly like testigo-usage. They are NOT committed —
// network-fetched locally, so validateBand skips any that are absent rather
// than failing: a contributor without the corpus fetched still gets a stdlib-
// only validation, just a narrower one.
func ossCorpusSweeps(root string) []corpusSweep {
	base := filepath.Join(root, "..", "oss-corpus")
	return []corpusSweep{
		{name: "shiori", dir: filepath.Join(base, "shiori"), patterns: []string{"./..."}},
		{name: "owncast", dir: filepath.Join(base, "owncast"), patterns: []string{"./..."}},
		{name: "authelia", dir: filepath.Join(base, "authelia"), patterns: []string{"./..."}},
	}
}

// runCalibrate resolves the affine anchor coefficients from the bad and clean
// corpora, validates them against the stdlib band, and either rewrites the
// anchors block of default.yaml or (with --check) verifies the committed block
// still matches the current sweep.
func runCalibrate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("calibrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "validate the committed anchors without rewriting default.yaml")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, _, err := score.Load("")
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio

	root, err := moduleRoot()
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}

	bad, err := rawScores(filepath.Join(root, "testdata", "calibration", "corpus"), cfg, []string{"./..."})
	if err != nil {
		fmt.Fprintln(stderr, "testscore: bad corpus:", err)
		return 2
	}
	clean, err := rawScores(filepath.Join(root, "testdata", "calibration", "clean-corpus"), cfg, []string{"./..."})
	if err != nil {
		fmt.Fprintln(stderr, "testscore: clean corpus:", err)
		return 2
	}
	sweeps := append([]corpusSweep{{name: "stdlib", dir: root, patterns: stdlibPatterns}}, ossCorpusSweeps(root)...)
	validation, included, err := combinedRawScores(sweeps, cfg)
	if err != nil {
		fmt.Fprintln(stderr, "testscore: validation sweep:", err)
		return 2
	}
	fmt.Fprintf(stderr, "calibrate: validation sweep includes: %s\n", strings.Join(included, ", "))
	for i, name := range categoryNames {
		fmt.Fprintf(stderr, "calibrate: RAW %s bad=%s clean=%s validation=%s\n", name, fmtPtr(scorePtrs(bad)[i]), fmtPtr(scorePtrs(clean)[i]), fmtPtr(scorePtrs(validation)[i]))
	}

	// Resolve each category, keeping the existing coefficient where a corpus is
	// null or the anchor is ill-conditioned.
	resolved := cfg.Anchors
	rb, rc := scorePtrs(bad), scorePtrs(clean)
	for i, name := range categoryNames {
		if rb[i] == nil || rc[i] == nil {
			fmt.Fprintf(stderr, "calibrate: keeping %s anchor: raw is null (bad=%v clean=%v)\n", name, fmtPtr(rb[i]), fmtPtr(rc[i]))
			continue
		}
		an, ok := score.ResolveAnchor(*rb[i], *rc[i], anchorBadTarget[i], anchorCleanTarget)
		if !ok {
			fmt.Fprintf(stderr, "calibrate: keeping %s anchor: ill-conditioned (bad=%.1f clean=%.1f too close)\n", name, *rb[i], *rc[i])
			continue
		}
		setAnchor(&resolved, i, an)
	}

	// Validate per category: a category whose resolved coefficients land the
	// validation sweep (stdlib plus whichever Fase 15.3 OSS corpora are present)
	// outside the band is reverted to its committed coefficient — identity for a
	// category never calibrated before. This is not hand-tuning: it declines to
	// apply an unvalidated transform, keeping the categories that DO validate
	// (e.g. determinism/legibility once the bad corpus is pervasively seeded)
	// instead of letting one atypical category (coupling, where mature code
	// legitimately scores ~98 and never lands mid-band) reject the whole set.
	published := scorePtrs(score.ApplyAnchors(validation, resolved))
	calibrated := 0
	for i, name := range categoryNames {
		if published[i] == nil {
			continue
		}
		if *published[i] < stdlibBandLow || *published[i] > stdlibBandHigh {
			fmt.Fprintf(stderr, "calibrate: validation sweep %s = %.1f outside band [%.0f, %.0f]; keeping committed anchor\n", name, *published[i], stdlibBandLow, stdlibBandHigh)
			setAnchor(&resolved, i, anchorAt(cfg.Anchors, i))
			continue
		}
		calibrated++
	}
	if calibrated == 0 {
		fmt.Fprintln(stderr, "calibrate: no category validated in band; nothing to write")
		return 1
	}

	// Resolve the overall S curve from the bad/clean corpus bases, computed on
	// the finalised category anchors so the overall inherits the same anchored
	// category scale. Revert to the committed curve if the validation sweep's
	// overall lands outside the same band the categories are held to.
	resolvedOverall := cfg.Overall
	baseBad, okB := score.OverallBase(score.ApplyAnchors(bad, resolved), cfg.CategoryWeights.Vector())
	baseClean, okC := score.OverallBase(score.ApplyAnchors(clean, resolved), cfg.CategoryWeights.Vector())
	if okB && okC {
		fmt.Fprintf(stderr, "calibrate: RAW overall bad=%.1f clean=%.1f\n", baseBad, baseClean)
		if oc, ok := score.ResolveOverall(baseBad, baseClean); ok {
			trial := cfg
			trial.Overall = oc
			ov := score.OverallScore(score.ApplyAnchors(validation, resolved), trial)
			if ov != nil && (*ov < stdlibBandLow || *ov > stdlibBandHigh) {
				fmt.Fprintf(stderr, "calibrate: validation sweep overall = %.1f outside band [%.0f, %.0f]; keeping committed overall curve\n", *ov, stdlibBandLow, stdlibBandHigh)
			} else {
				resolvedOverall = oc
				fmt.Fprintf(stderr, "calibrate: overall curve m=%.4f k=%.4f (validation sweep = %s)\n", oc.Midpoint, oc.Steepness, fmtPtr(ov))
			}
		}
	}

	if *check {
		if !anchorsClose(resolved, cfg.Anchors) || !overallClose(resolvedOverall, cfg.Overall) {
			fmt.Fprintln(stderr, "calibrate --check: committed anchors differ from the current sweep; run `testscore calibrate`")
			return 1
		}
		fmt.Fprintln(stdout, "calibrate --check: anchors up to date")
		return 0
	}

	if err := writeCalibration(root, resolvedOverall, resolved); err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	fmt.Fprintln(stdout, "calibrate: wrote anchors to internal/score/default.yaml")
	return 0
}

// rawScores sweeps a corpus and returns the UNRESCALED module scores. It builds
// the minimal findings ModuleScores needs (pkg, rule, severity) straight from
// the diagnostics, avoiding report.Build so no anchor rescaling is applied.
func rawScores(dir string, cfg score.Config, patterns []string) (model.Scores, error) {
	corpus, err := load.Load(dir, patterns...)
	if err != nil {
		return model.Scores{}, err
	}
	tm, results, err := driver.Analyze(corpus, detect.All...)
	if err != nil {
		return model.Scores{}, err
	}
	scores, _ := score.ModuleScores(tm, diagnosticFindings(results, cfg), cfg)
	return scores, nil
}

// combinedRawScores sweeps every sweep in order and merges their packages,
// matrices and findings into one combined validation corpus before scoring
// once with ModuleScores — one power-mean aggregate over stdlib plus every
// present OSS project, not an average of separate per-project scores. A sweep
// whose dir does not exist (an OSS corpus not fetched locally) is skipped, not
// an error: the validation sweep degrades to whichever corpora are present. It
// returns the names actually included, for the calibrate log line.
func combinedRawScores(sweeps []corpusSweep, cfg score.Config) (model.Scores, []string, error) {
	var pkgs []model.PkgModel
	var matrix model.Matrix
	var findings []model.Finding
	var included []string
	for _, s := range sweeps {
		if _, err := os.Stat(s.dir); err != nil {
			continue
		}
		corpus, err := load.Load(s.dir, s.patterns...)
		if err != nil {
			return model.Scores{}, nil, fmt.Errorf("%s: %w", s.name, err)
		}
		tm, results, err := driver.Analyze(corpus, detect.All...)
		if err != nil {
			return model.Scores{}, nil, fmt.Errorf("%s: %w", s.name, err)
		}
		pkgs = append(pkgs, tm.Packages...)
		matrix = addMatrix(matrix, tm.Matrix)
		findings = append(findings, diagnosticFindings(results, cfg)...)
		included = append(included, s.name)
	}
	combined := &model.TestModel{Packages: pkgs, Matrix: matrix}
	scores, _ := score.ModuleScores(combined, findings, cfg)
	return scores, included, nil
}

func addMatrix(a, b model.Matrix) model.Matrix {
	addRow := func(x, y model.ScopeRow) model.ScopeRow {
		return model.ScopeRow{Narrow: x.Narrow + y.Narrow, Medium: x.Medium + y.Medium, Broad: x.Broad + y.Broad}
	}
	return model.Matrix{
		Small:  addRow(a.Small, b.Small),
		Medium: addRow(a.Medium, b.Medium),
		Large:  addRow(a.Large, b.Large),
	}
}

// diagnosticFindings builds the minimal findings ModuleScores/PackageScores need
// (pkg, rule, severity) straight from analyzer diagnostics, avoiding report.Build
// so no anchor rescaling is applied.
func diagnosticFindings(results *driver.Results, cfg score.Config) []model.Finding {
	findings := make([]model.Finding, 0, len(results.Diagnostics))
	for _, d := range results.Diagnostics {
		findings = append(findings, model.Finding{
			PkgPath:  d.Pkg.PkgPath,
			Rule:     d.Category,
			Severity: cfg.Rule(d.Category).Severity,
		})
	}
	return findings
}

func scorePtrs(s model.Scores) [5]*float64 {
	return [5]*float64{s.Coupling, s.Fragility, s.Legibility, s.Determinism, s.Pyramid}
}

func setAnchor(an *score.Anchors, i int, v score.Anchor) {
	switch i {
	case 0:
		an.Coupling = v
	case 1:
		an.Fragility = v
	case 2:
		an.Legibility = v
	case 3:
		an.Determinism = v
	case 4:
		an.Pyramid = v
	}
}

func anchorAt(an score.Anchors, i int) score.Anchor {
	return [5]score.Anchor{an.Coupling, an.Fragility, an.Legibility, an.Determinism, an.Pyramid}[i]
}

func anchorsClose(a, b score.Anchors) bool {
	const tol = 1e-6
	for i := range categoryNames {
		x, y := anchorAt(a, i), anchorAt(b, i)
		if math.Abs(x.A-y.A) > tol || math.Abs(x.B-y.B) > tol {
			return false
		}
	}
	return true
}

func overallClose(a, b score.OverallCurve) bool {
	const tol = 1e-6
	return math.Abs(a.Midpoint-b.Midpoint) <= tol && math.Abs(a.Steepness-b.Steepness) <= tol
}

func fmtPtr(p *float64) string {
	if p == nil {
		return "null"
	}
	return fmt.Sprintf("%.1f", *p)
}

// writeCalibration rewrites the trailing calibration blocks (the overall S
// curve followed by the per-category anchors) of default.yaml in place, keeping
// six-decimal formatting consistent with the other calibrated fields. Both
// blocks are emitted together because the overall curve is resolved on the
// anchored category scale, so the two must never drift out of sync.
func writeCalibration(root string, overall score.OverallCurve, an score.Anchors) error {
	path := filepath.Join(root, "internal", "score", "default.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(b)
	head := content
	// Truncate at the overall block (it precedes anchors); fall back to the
	// anchors marker for a file written before the overall block existed.
	if i := strings.Index(content, "# overall:"); i >= 0 {
		head = content[:i]
	} else if i := strings.Index(content, "\noverall:"); i >= 0 {
		head = content[:i+1]
	} else if i := strings.Index(content, "# anchors:"); i >= 0 {
		head = content[:i]
	} else if i := strings.Index(content, "\nanchors:"); i >= 0 {
		head = content[:i+1]
	}
	if !strings.HasSuffix(head, "\n") {
		head += "\n"
	}
	line := func(name string, a score.Anchor) string {
		return fmt.Sprintf("  %s: {a: %.6f, b: %.6f}\n", name, a.A, a.B)
	}
	overallBlock := "# overall: logistic that maps the worst-dominating power mean of the published\n" +
		"# categories into the single 1-100 score, resolved by `testscore calibrate` so\n" +
		"# the bad corpus base lands at ~35 and the clean corpus base at ~95.\n" +
		fmt.Sprintf("overall: {midpoint: %.6f, steepness: %.6f}\n", overall.Midpoint, overall.Steepness)
	anchorBlock := "# anchors: affine published = a*raw + b per category, resolved by\n" +
		"# `testscore calibrate` from the bad corpus (~35) and the clean corpus (~95),\n" +
		"# validated against the stdlib sweep (60-85 band).\n" +
		"anchors:\n" +
		line("coupling", an.Coupling) +
		line("fragility", an.Fragility) +
		line("legibility", an.Legibility) +
		line("determinism", an.Determinism) +
		line("pyramid", an.Pyramid)
	return os.WriteFile(path, []byte(head+overallBlock+anchorBlock), 0o644)
}

// moduleRoot walks up from the working directory to the nearest go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above working directory")
		}
		dir = parent
	}
}
