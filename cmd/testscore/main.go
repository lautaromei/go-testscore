package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/report"
	"github.com/lautaromei/testscore/internal/score"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "calibrate" {
		return runCalibrate(args[1:], stdout, stderr)
	}
	fs := flag.NewFlagSet("testscore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "emit canonical JSON report")
	explainOut := fs.Bool("explain", false, "append an actionable analysis: weakest category, biggest point-recovering fixes, pyramid advice")
	baselinePath := fs.String("baseline", "", "fail on findings absent from this JSON report")
	configPath := fs.String("config", "", "scoring YAML (embedded defaults when omitted)")
	buildTags := fs.String("tags", "", "go build tags for test selection, e.g. \"unit,integration\" (matches //go:build)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	patterns := fs.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}

	cfg, checksum, err := score.Load(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio
	detect.L5Threshold = cfg.Thresholds.SetupLOC
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	corpus, err := load.LoadWithTags(dir, *buildTags, patterns...)
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	tm, results, err := driver.Analyze(corpus, detect.All...)
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	r := report.Build(corpus, tm, results, cfg, checksum)

	if *jsonOut {
		b, err := report.JSON(r)
		if err != nil {
			fmt.Fprintln(stderr, "testscore:", err)
			return 2
		}
		if _, err := stdout.Write(b); err != nil {
			fmt.Fprintln(stderr, "testscore:", err)
			return 2
		}
	} else {
		writeHuman(stdout, tm, r, cfg)
	}
	if *explainOut {
		writeExplain(stdout, tm, r, cfg)
	}
	if *baselinePath != "" {
		base, err := readBaseline(*baselinePath)
		if err != nil {
			fmt.Fprintln(stderr, "testscore:", err)
			return 2
		}
		if hasRegression(r, base, cfg) {
			return 1
		}
	}
	return 0
}

func writeHuman(w io.Writer, tm *model.TestModel, r model.Report, cfg score.Config) {
	fmt.Fprintln(w, "PACKAGE\tTESTS\tCOUPLING\tFRAGILITY\tLEGIBILITY\tDETERMINISM\tPYRAMID")
	for _, p := range tm.Packages {
		s := score.PackageScores(p, r.Findings, cfg)
		fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\t%s\t%s\n", p.PkgPath, len(p.Tests),
			fmtScore(s.Coupling), fmtScore(s.Fragility), fmtScore(s.Legibility), fmtScore(s.Determinism), fmtScore(s.Pyramid))
	}
	fmt.Fprintf(w, "\nOVERALL\t%s\t(single 1-100 score: worst-dominating mean of the categories below, S-curved and corpus-anchored)\n", fmtScore(r.Overall))
	fmt.Fprintf(w, "SCORES\tcoupling %s\tfragility %s\tlegibility %s\tdeterminism %s\tpyramid %s\n",
		fmtScore(r.Scores.Coupling), fmtScore(r.Scores.Fragility), fmtScore(r.Scores.Legibility), fmtScore(r.Scores.Determinism), fmtScore(r.Scores.Pyramid))
	fmt.Fprintf(w, "WORST\tcoupling %s\tfragility %s\tlegibility %s\tdeterminism %s\tpyramid %s\n",
		fmtWorst(r.WorstPackages.Coupling), fmtWorst(r.WorstPackages.Fragility), fmtWorst(r.WorstPackages.Legibility), fmtWorst(r.WorstPackages.Determinism), fmtWorst(r.WorstPackages.Pyramid))
	fmt.Fprintf(w, "CONFIDENCE\t%s\tcalibrated %d\tprovisional %d\tinformational %d\treviewed %d\n", r.Confidence.Level, r.Confidence.CalibratedRules, r.Confidence.ProvisionalRules, r.Confidence.InformationalRules, r.Confidence.ReviewedFindings)
	fmt.Fprintf(w, "MOCK-USAGE\t%s\tlogic-blocks %d\t(informational: interaction expectations on mocks, S-curved; logic-blocks = mocks reimplementing production behavior)\n", fmtScore(r.MockUsage), r.MockLogicBlocks)
	fmt.Fprintln(w, "\nMATRIX\tnarrow\tmedium\tbroad")
	fmt.Fprintf(w, "small\t%d\t%d\t%d\nmedium\t%d\t%d\t%d\nlarge\t%d\t%d\t%d\n",
		r.Matrix.Small.Narrow, r.Matrix.Small.Medium, r.Matrix.Small.Broad,
		r.Matrix.Medium.Narrow, r.Matrix.Medium.Medium, r.Matrix.Medium.Broad,
		r.Matrix.Large.Narrow, r.Matrix.Large.Medium, r.Matrix.Large.Broad)
}

// ruleFix maps each rule to the one-line remediation surfaced in the analysis.
// Keyed by rule id so it stays in sync with the catalog regardless of message
// wording.
var ruleFix = map[string]string{
	"interaction-ratio":     "assert the SUT's return value; drop EXPECT()/On() that only re-check the call",
	"mock-logic":            "move logic out of the mock closure; let it return a canned value",
	"error-string-compare":  "compare with errors.Is or a sentinel, not the error's string",
	"deepequal-assert":      "use cmp.Diff or a targeted field check instead of reflect.DeepEqual",
	"assertion-helper":      "inline the check or return a value; don't fail the test from a helper outside a Test func",
	"oversized-setup":       "extract fixtures/builders; shrink the pre-SUT setup block",
	"helper-missing-marker": "call t.Helper() at the top of the helper",
	"sleep-in-test":         "replace time.Sleep with synchronisation (channel, poll, fake clock)",
	"narrow-large":          "split the broad/large test or push the logic down to a focused unit test",
	"intent-mismatch":       "align the test name/assertions with what it actually exercises",
	"phantom-skip":          "make the test run unconditionally, or move it behind a real build tag",
}

// writeExplain appends the actionable analysis section: the weakest category,
// the fixes that recover the most published points (leave-one-out re-scored),
// concrete example findings, and pyramid-shape advice.
func writeExplain(w io.Writer, tm *model.TestModel, r model.Report, cfg score.Config) {
	ex := score.Explain(tm, r.Findings, cfg)
	fmt.Fprintln(w, "\n=== ANALYSIS ===")
	if ex.Overall == nil {
		fmt.Fprintln(w, "no applicable category (no scorable tests found)")
		return
	}
	fmt.Fprintf(w, "overall %.0f/100", *ex.Overall)
	if ex.Weakest != "" {
		fmt.Fprintf(w, " — weakest: %s (%.0f)", ex.Weakest, ex.WeakestV)
	}
	fmt.Fprintln(w)

	// Biggest wins: only rules whose fix actually moves the published overall.
	fmt.Fprintln(w, "\nBIGGEST WINS (published points recovered if fully fixed)")
	shown := 0
	for _, win := range ex.Wins {
		if win.OverallGain < 0.5 && shown > 0 {
			continue
		}
		fmt.Fprintf(w, "  +%-4.0f overall  %s ×%d  (%s +%.0f)\n", win.OverallGain, win.Rule, win.Count, win.Category, win.CategoryGain)
		fmt.Fprintf(w, "        fix: %s\n", ruleFix[win.Rule])
		if shown == 0 {
			for _, line := range exampleFindings(r.Findings, win.Rule, 3) {
				fmt.Fprintf(w, "        e.g. %s\n", line)
			}
		}
		shown++
		if shown >= 5 {
			break
		}
	}
	if shown == 0 {
		fmt.Fprintln(w, "  none — no single rule fix would move the overall score")
	}

	// Pyramid shape advice.
	if lines := matrixAdvice(r.Matrix, cfg.Targets); len(lines) > 0 {
		fmt.Fprintln(w, "\nPYRAMID SHAPE (share vs target)")
		for _, l := range lines {
			fmt.Fprintln(w, "  "+l)
		}
	}
}

// exampleFindings returns up to n "file:line  message" lines for a rule.
func exampleFindings(findings []model.Finding, rule string, n int) []string {
	var out []string
	for _, f := range findings {
		if f.Rule != rule {
			continue
		}
		out = append(out, fmt.Sprintf("%s:%d  %s", f.File, f.Line, f.Message))
		if len(out) >= n {
			break
		}
	}
	return out
}

// matrixAdvice reports each size/scope share that deviates from its target by
// more than 5 points, with the direction of the fix.
func matrixAdvice(m model.Matrix, t score.Targets) []string {
	total := m.Small.Narrow + m.Small.Medium + m.Small.Broad + m.Medium.Narrow + m.Medium.Medium + m.Medium.Broad + m.Large.Narrow + m.Large.Medium + m.Large.Broad
	if total == 0 {
		return nil
	}
	pct := func(n int) float64 { return float64(n) * 100 / float64(total) }
	medium := m.Medium.Narrow + m.Medium.Medium + m.Medium.Broad
	var out []string
	check := func(label string, got, target float64, lowHint, highHint string) {
		if got < target-5 && lowHint != "" {
			out = append(out, fmt.Sprintf("%s %.0f%% (target %.0f%%) — %s", label, got, target, lowHint))
		} else if got > target+5 && highHint != "" {
			out = append(out, fmt.Sprintf("%s %.0f%% (target %.0f%%) — %s", label, got, target, highHint))
		}
	}
	check("small/narrow", pct(m.Small.Narrow), t.SmallNarrow, "too few focused unit tests", "")
	check("medium", pct(medium), t.Medium, "", "")
	check("large/broad", pct(m.Large.Broad), t.LargeBroad, "", "too many broad/e2e tests; push logic down to units")
	return out
}

// fmtScore renders a category score with zero decimals (the measurement's
// precision does not support a decimal place — see calibration-plan.md 15.4),
// or an en dash when the category is inapplicable (nil: no observable
// precondition in the analyzed tests).
func fmtScore(v *float64) string {
	if v == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f", *v)
}

// fmtWorst renders the package that drove a category's module score, or an en
// dash when the category has no applicable package (WorstPackage.Path empty).
func fmtWorst(wp model.WorstPackage) string {
	if wp.Path == "" {
		return "–"
	}
	return fmt.Sprintf("%s (%.0f)", wp.Path, wp.Score)
}

func readBaseline(path string) (model.Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return model.Report{}, err
	}
	var r model.Report
	if err := json.Unmarshal(b, &r); err != nil {
		return model.Report{}, fmt.Errorf("parse baseline: %w", err)
	}
	return r, nil
}

func hasRegression(current, baseline model.Report, cfg score.Config) bool {
	known := make([]string, 0, len(baseline.Findings))
	for _, f := range baseline.Findings {
		known = append(known, f.Fingerprint)
	}
	sort.Strings(known)
	for _, f := range current.Findings {
		i := sort.SearchStrings(known, f.Fingerprint)
		if i == len(known) || known[i] != f.Fingerprint {
			return true
		}
	}
	return score.MatrixDistance(current.Matrix, cfg.Targets) > score.MatrixDistance(baseline.Matrix, cfg.Targets)+0.0001
}
