package classify_test

import (
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lautaromei/testscore/internal/classify"
)

// sutReporter turns the sut Result into a diagnostic so analysistest can assert
// it. It keeps the sut analyzer itself free of diagnostics: reporting from a
// _test.go position also avoids the cross-variant duplication that shared
// production files would cause.
var sutReporter = &analysis.Analyzer{
	Name:     "sutreporter",
	Doc:      "reports sut results for testing",
	Requires: []*analysis.Analyzer{classify.SUT},
	Run: func(pass *analysis.Pass) (any, error) {
		info := pass.ResultOf[classify.SUT].(*classify.SUTInfo)
		if info.SUTPkg == nil {
			return nil, nil
		}
		for _, f := range pass.Files {
			tf := pass.Fset.File(f.Pos())
			if tf == nil || !strings.HasSuffix(tf.Name(), "_test.go") {
				continue
			}
			pass.Report(analysis.Diagnostic{
				Pos:     f.Name.Pos(),
				Message: "sut: pkg=" + info.SUTPkg.Path() + " whitebox=" + boolStr(info.WhiteBox),
			})
			break
		}
		return nil, nil
	},
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestSUT(t *testing.T) {
	dir := analysistest.TestData()
	analysistest.Run(t, dir, sutReporter, "wbox", "bbox", "xport")
}
