package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// CmlRule is the rule id (and diagnostic Category) for a mock closure that
// reimplements production behavior. It scores in the coupling category.
const CmlRule = "mock-logic"

// Cml flags interaction expectations whose closure carries logic instead of
// returning a canned value: a .Do/.DoAndReturn/.Return(func...) whose body
// branches, loops, or runs several statements (classify.isMockLogicBlock). A
// mock is supposed to return fixtures; logic inside it is a smell in several
// shapes seen across real repos — hidden assertions on the arguments
// (require/assert inside DoAndReturn), a reimplementation of the collaborator's
// behavior (cast the out-param and populate it, compute the return from the
// query), injected control flow (random failures), or building a sub-mock. All
// couple the test to the SUT's internal collaboration and duplicate behavior
// that rots in parallel with production (Meszaros: keep logic out of test
// doubles). It is the second coupling signal alongside C1, catching the
// deferred-verification frameworks (gomock/testify) that C1's assertion-ratio
// never sees.
var Cml = &analysis.Analyzer{
	Name:     "cmlmocklogic",
	Doc:      "mock-logic: a mock expectation closure reimplements production behavior",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runCml,
}

func runCml(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		for _, pos := range t.MockLogicPos {
			pass.Report(analysis.Diagnostic{
				Pos:      pos,
				Category: CmlRule,
				Message:  "mock closure carries logic (assertions, branching, or computation); keep behavior in the test and let the mock return a canned value",
			})
		}
	}
	return nil, nil
}
