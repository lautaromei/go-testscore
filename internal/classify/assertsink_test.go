package classify_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lautaromei/testscore/internal/classify"
)

func TestAssertSink(t *testing.T) {
	dir := analysistest.TestData()
	analysistest.Run(t, dir, classify.AssertSink, "helper", "a", "duckhandle")
}
