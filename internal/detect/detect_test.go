package detect_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lautaromei/testscore/internal/detect"
)

func TestF1(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.F1, "f1")
}

func TestD1(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.D1, "d1")
}

func TestL4(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.L4, "l4")
}

func TestC1(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.C1, "c1")
}
