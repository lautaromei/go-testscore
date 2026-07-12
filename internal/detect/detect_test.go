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

func TestP2(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.P2, "p2")
}

func TestP3(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.P3, "p3", "p3optout")
}

func TestP4(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.P4, "p4")
}

func TestL5(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.L5, "l5")
}

func TestF3(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.F3, "f3")
}

func TestL8(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.L8, "l8")
}

func TestCml(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), detect.Cml, "cml")
}
