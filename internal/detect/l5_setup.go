package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// L5Rule is the rule id (and diagnostic Category) for oversized test setup.
const L5Rule = "oversized-setup"

// L5Threshold is the setup-line budget above which a test is flagged. It is set
// from cfg.Thresholds.SetupLOC after the config loads (like C1Threshold), so
// detect stays free of an import cycle on score.
var L5Threshold = 15

// L5 flags tests whose setup (lines before the first SUT call) is long enough to
// obscure what the test actually verifies. A long preamble is a legibility
// smell: the assertion is buried under fixture construction that belongs in a
// builder or shared helper.
var L5 = &analysis.Analyzer{
	Name:     "l5setup",
	Doc:      "L5: a test's setup is long enough to obscure what it actually verifies",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runL5,
}

func runL5(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		// A test with no identified SUT call has nothing for its preamble to
		// obscure: it is either a pure subtest dispatcher (the real work runs
		// in a nested t.Run scored separately) or a call the classifier can't
		// attribute (e.g. hidden behind a local helper). SetupLOC in that case
		// falls back to the whole body, which is not evidence of a genuine
		// oversized setup, so it is excluded rather than guessed at.
		if len(t.SUTCalls) == 0 {
			continue
		}
		if t.SetupLOC > L5Threshold {
			pass.Report(analysis.Diagnostic{
				Pos:      t.Pos,
				Category: L5Rule,
				Message:  "test setup is long enough to obscure what it verifies; extract a builder/fixture helper",
			})
		}
	}
	return nil, nil
}
