package driver_test

import (
	"path/filepath"
	"testing"

	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
)

// TestBuildTestModelHermetic exercises the whole pipeline on a self-contained
// module (no external corpus): a double in a sibling package that does not import
// the code under test, and an assertion helper in its own package. It verifies the
// facts that must cross package boundaries — the double is classified as a spy, the
// remote assert helper is recognized as a sink, and origins are resolved.
func TestBuildTestModelHermetic(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("testdata", "mod"))
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := load.Load(dir, "./...")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	tm, _, err := driver.BuildTestModel(corpus)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if tm.Module != "example.com/calcmod" {
		t.Errorf("module = %q, want example.com/calcmod", tm.Module)
	}

	pm := findPkg(tm, "example.com/calcmod/calc_test")
	if pm == nil {
		t.Fatalf("no PkgModel for calc_test; got %+v", tm.Packages)
	}
	if pm.SUT != "example.com/calcmod/calc" {
		t.Errorf("SUT = %q, want example.com/calcmod/calc", pm.SUT)
	}
	if pm.WhiteBox {
		t.Error("WhiteBox = true, want false for an external test package")
	}
	if len(pm.Tests) != 1 {
		t.Fatalf("got %d tests, want 1: %+v", len(pm.Tests), pm.Tests)
	}
	tf := pm.Tests[0]
	if tf.Name != "TestTotalDoublesStoredValue" {
		t.Errorf("test name = %q", tf.Name)
	}

	// The double lives in calctest and records its calls, so it must be a spy.
	if len(tf.Doubles) != 1 || tf.Doubles[0].Type != "StoreDouble" || !tf.Doubles[0].Spy {
		t.Errorf("doubles = %+v, want one StoreDouble spy", tf.Doubles)
	}

	// The SUT constructor and method are both calls into calc.
	if !hasSUTCall(tf, "New") || !hasSUTCall(tf, "Total") {
		t.Errorf("sutCalls = %+v, want New and Total", tf.SUTCalls)
	}

	// One assert reads the SUT return (Total), one reads the double's call log.
	origins := map[string]int{}
	for _, a := range tf.Asserts {
		origins[a.Origin]++
	}
	if origins[model.OriginSUTReturn] == 0 {
		t.Errorf("no sut-return assert; asserts = %+v", tf.Asserts)
	}
	if origins[model.OriginDoubleState] == 0 {
		t.Errorf("no double-state assert; asserts = %+v", tf.Asserts)
	}
}

func findPkg(tm *model.TestModel, path string) *model.PkgModel {
	for i := range tm.Packages {
		if tm.Packages[i].PkgPath == path {
			return &tm.Packages[i]
		}
	}
	return nil
}

func hasSUTCall(tf model.TestFunc, name string) bool {
	for _, c := range tf.SUTCalls {
		if c.Func == name {
			return true
		}
	}
	return false
}
