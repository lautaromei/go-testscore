// Package detect holds the layer-2 rule detectors. Each detector is a small
// analyzer that consumes the layer-1 TestModel (and, where a rule is about the
// classifiers' raw output rather than per-test data, a classifier directly) and
// reports analysis.Diagnostics whose Category is the rule id. Detectors never
// re-parse or re-classify: all semantic work lives in layer 1.
package detect

import (
	"github.com/lautaromei/testscore/internal/classify"
	"github.com/lautaromei/testscore/internal/model"
	"golang.org/x/tools/go/analysis"
)

// All is the stable detector set used by the CLI.
var All = []*analysis.Analyzer{F1, F3, D1, L4, L5, L8, C1, Cml, P2, P3, P4}

// pkgModel returns the TestModel for the analyzed package, or nil when the
// package is not a test package.
func pkgModel(pass *analysis.Pass) *model.PkgModel {
	pm, _ := pass.ResultOf[classify.TestModel].(*model.PkgModel)
	return pm
}

func countOrigins(t model.TestFunc) (doubleState, sutReturn int) {
	for _, a := range t.Asserts {
		switch a.Origin {
		case model.OriginDoubleState:
			doubleState++
		case model.OriginSUTReturn:
			sutReturn++
		}
	}
	return doubleState, sutReturn
}

func hasCap(t model.TestFunc, name string) bool {
	for _, c := range t.Caps {
		if c == name {
			return true
		}
	}
	return false
}
