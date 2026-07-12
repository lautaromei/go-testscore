package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// F3Rule is the rule id (and diagnostic Category) for asserting via
// reflect.DeepEqual.
const F3Rule = "deepequal-assert"

// F3 flags tests that assert via reflect.DeepEqual: a comparison by full
// structural equality is brittle to changes unrelated to what the test cares
// about (an added field, a reordered slice, a different unexported bookkeeping
// value). A targeted field comparison or a semantic diff degrades more
// gracefully when the type under test grows.
var F3 = &analysis.Analyzer{
	Name:     "f3deepequal",
	Doc:      "F3: a test asserts via reflect.DeepEqual, which is brittle to unrelated representation changes",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runF3,
}

func runF3(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		if len(t.DeepEqualLines) == 0 {
			continue
		}
		pass.Report(analysis.Diagnostic{
			Pos:      t.Pos,
			Category: F3Rule,
			Message:  "test asserts via reflect.DeepEqual; prefer a targeted field comparison or a semantic diff",
		})
	}
	return nil, nil
}
