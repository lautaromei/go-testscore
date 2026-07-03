package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// D1Rule is the rule id (and diagnostic Category) for sleeping in a test.
const D1Rule = "sleep-in-test"

// capSleepName is the capability name CapSet reports for time.Sleep.
const capSleepName = "Sleep"

// D1 flags tests that transitively reach time.Sleep. A fixed sleep couples the
// test to wall-clock timing: it is both slow and flaky. Asynchronous work should
// be awaited by polling a condition (or a fake clock), never by sleeping.
var D1 = &analysis.Analyzer{
	Name:     "d1sleep",
	Doc:      "D1: a test reaches time.Sleep",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runD1,
}

func runD1(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		if !hasCap(t, capSleepName) {
			continue
		}
		pass.Report(analysis.Diagnostic{
			Pos:      t.Pos,
			Category: D1Rule,
			Message:  "test reaches time.Sleep; wait on a condition or a fake clock instead of sleeping",
		})
	}
	return nil, nil
}
