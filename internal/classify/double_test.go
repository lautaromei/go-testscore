package classify_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lautaromei/testscore/internal/classify"
)

func TestDouble(t *testing.T) {
	dir := analysistest.TestData()
	// cart: white-box double declared in a _test.go file (plain double).
	// mailertest: footest-convention package with a spy plus a data fixture.
	analysistest.Run(t, dir, classify.Double, "cart", "mailertest")
}
