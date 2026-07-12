package detect

import (
	"go/types"

	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// L8Rule is the rule id (and diagnostic Category) for an assert-sink helper
// missing t.Helper().
const L8Rule = "helper-missing-marker"

// L8 flags named helper functions that can fail or skip a test (assert sinks,
// per AssertSink) but never call their handle's Helper() method. Without it, a
// failure inside the helper is reported at the helper's own line instead of
// the caller's, making the test output point at the wrong place.
var L8 = &analysis.Analyzer{
	Name:     "l8helper",
	Doc:      "L8: an assert-sink helper does not call t.Helper(), so failures point at the wrong line",
	Requires: []*analysis.Analyzer{classify.AssertSink},
	Run:      runL8,
}

func runL8(pass *analysis.Pass) (any, error) {
	sinks, _ := pass.ResultOf[classify.AssertSink].(map[*types.Func]classify.SinkProfile)
	for fn, p := range sinks {
		if p.IsEntrypoint || p.CallsHelper {
			continue
		}
		pass.Report(analysis.Diagnostic{
			Pos:      fn.Pos(),
			Category: L8Rule,
			Message:  "assert-sink helper does not call t.Helper(); a failure inside it will point at this line instead of its caller's",
		})
	}
	return nil, nil
}
