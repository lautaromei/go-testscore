package detect

import (
	"go/types"
	"sort"
	"strings"

	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// L4Rule is the rule id (and diagnostic Category) for assertion helpers.
const L4Rule = "assertion-helper"

// L4 flags functions that fail the test on the caller's behalf: an assert sink
// that is not itself a Test/Benchmark/Fuzz function. Home-grown assertion helpers
// hide the flow of a test — the reader cannot see what is checked without opening
// the helper — and obscure the failing line. This is deliberately broad in v1
// (setup helpers whose only failure is a t.Fatal on preparation error are still
// reported, at low severity) and refined later by the config layer.
var L4 = &analysis.Analyzer{
	Name:     "l4helper",
	Doc:      "L4: a non-test function acts as an assertion helper",
	Requires: []*analysis.Analyzer{classify.AssertSink, classify.SUT},
	Run:      runL4,
}

func runL4(pass *analysis.Pass) (any, error) {
	sut := pass.ResultOf[classify.SUT].(*classify.SUTInfo)
	if sut.SUTPkg == nil {
		return nil, nil // only test packages have assertion helpers
	}
	sinks := pass.ResultOf[classify.AssertSink].(map[*types.Func]bool)

	var funcs []*types.Func
	for fn := range sinks {
		if !isTestRunner(fn) {
			funcs = append(funcs, fn)
		}
	}
	sort.Slice(funcs, func(i, j int) bool { return funcs[i].Pos() < funcs[j].Pos() })

	for _, fn := range funcs {
		pass.Report(analysis.Diagnostic{
			Pos:      fn.Pos(),
			Category: L4Rule,
			Message:  "assertion helper fails the test outside a Test function; inline the check or return a value for the test to assert",
		})
	}
	return nil, nil
}

// isTestRunner reports whether fn is a package-level test entry point the go test
// tool runs directly (TestXxx, BenchmarkXxx, FuzzXxx), which legitimately fails
// the test and is not a helper.
func isTestRunner(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() != nil {
		return false
	}
	name := fn.Name()
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz"} {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := name[len(prefix):]
		if rest == "" {
			return true // TestMain, and bare Test/Benchmark/Fuzz
		}
		r := rune(rest[0])
		return !(r >= 'a' && r <= 'z')
	}
	return false
}
