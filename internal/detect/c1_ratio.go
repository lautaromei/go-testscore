package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// C1Rule is the rule id (and diagnostic Category) for interaction-heavy tests.
const C1Rule = "interaction-ratio"

// C1Threshold is the maximum tolerated ratio of interaction assertions
// (double-state) to state assertions (sut-return) before a test is flagged. It
// is exported so a later config layer can override it; the default follows the
// guidance that interaction testing is a last resort, not the default.
var C1Threshold = 2.0

// C1 flags tests that verify interactions far more than state: a high ratio of
// assertions reading a double's recorded calls to assertions reading the SUT's
// return value. Such tests couple to how the SUT collaborates rather than what
// it produces, and break on refactors that preserve behavior.
var C1 = &analysis.Analyzer{
	Name:     "c1ratio",
	Doc:      "C1: a test asserts interactions far more than state",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runC1,
}

func runC1(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		doubleState, sutReturn := countOrigins(t)
		// A deferred mock expectation (gomock EXPECT(), testify On()) is an
		// interaction assertion the framework verifies at teardown: it never
		// surfaces as an explicit double-state assert in the body, so C1's
		// origin-ratio was blind to it (an EXPECT()-heavy suite paid zero coupling
		// cost — see 1748 authelia expectations yielding ~2 findings). Counting
		// each verified expectation as interaction signal closes that gap; a test
		// that still asserts the SUT's result in proportion (ratio <= threshold)
		// stays clean, so mocking a boundary is not by itself penalised.
		interaction := doubleState + t.MockExpectations
		if interaction == 0 {
			continue
		}
		denom := sutReturn
		if denom < 1 {
			denom = 1
		}
		if float64(interaction)/float64(denom) > C1Threshold {
			pass.Report(analysis.Diagnostic{
				Pos:      t.Pos,
				Category: C1Rule,
				Message:  "test asserts interactions much more than state; prefer verifying the SUT's result over its calls to doubles",
			})
		}
	}
	return nil, nil
}
