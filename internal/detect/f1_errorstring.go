package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"github.com/lautaromei/testscore/internal/model"
	"golang.org/x/tools/go/analysis"
)

// F1Rule is the rule id (and diagnostic Category) for error-string comparison.
const F1Rule = "error-string-compare"

// F1 flags assertions that verify an error by its string message. Comparing
// err.Error() (or a formatted error) is a change-detector test: it breaks when a
// message is reworded even though behavior is unchanged. The idiomatic check is
// errors.Is against a sentinel or errors.As against a type.
var F1 = &analysis.Analyzer{
	Name:     "f1errorstring",
	Doc:      "F1: an assertion compares an error by its string message",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runF1,
}

func runF1(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		for _, a := range t.Asserts {
			if a.Origin != model.OriginErrorString {
				continue
			}
			pass.Report(analysis.Diagnostic{
				Pos:      a.Pos,
				Category: F1Rule,
				Message:  "asserts on an error's string message; compare with errors.Is or a sentinel error instead",
			})
		}
	}
	return nil, nil
}
