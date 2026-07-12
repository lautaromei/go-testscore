package driver_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
)

var update = flag.Bool("update", false, "rewrite golden files from the current output")

// TestGoldenAuctions pins the TestModel of the testigo-usage corpus's auctions
// packages byte-for-byte. It is skipped when the sibling corpus checkout is
// absent, so `go test ./...` stays green without it; the pinned CI gate lives in
// a later step.
func TestGoldenAuctions(t *testing.T) {
	root := moduleRoot(t)
	corpusDir := filepath.Join(root, "..", "testigo-usage")
	if _, err := os.Stat(filepath.Join(corpusDir, "go.mod")); err != nil {
		t.Skipf("corpus not present at %s", corpusDir)
	}

	corpus, err := load.Load(corpusDir, "./internal/auctions/...")
	if err != nil {
		t.Fatalf("load corpus: %v", err)
	}
	tm, _, err := driver.BuildTestModel(corpus)
	if err != nil {
		t.Fatalf("build test model: %v", err)
	}
	got, err := json.MarshalIndent(tm, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')

	goldenPath := filepath.Join(root, "testdata", "golden", "auctions.json")
	if *update {
		if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("auctions TestModel does not match golden.\nRegenerate with: go test ./internal/driver -run TestGoldenAuctions -update")
	}
}

// TestBuildTestModelDeterministic runs the pipeline twice in one process and
// requires identical output, guarding against map-iteration nondeterminism.
func TestBuildTestModelDeterministic(t *testing.T) {
	root := moduleRoot(t)
	corpusDir := filepath.Join(root, "..", "testigo-usage")
	if _, err := os.Stat(filepath.Join(corpusDir, "go.mod")); err != nil {
		t.Skipf("corpus not present at %s", corpusDir)
	}

	run := func() string {
		corpus, err := load.Load(corpusDir, "./internal/auctions/...")
		if err != nil {
			t.Fatalf("load corpus: %v", err)
		}
		tm, _, err := driver.BuildTestModel(corpus)
		if err != nil {
			t.Fatalf("build test model: %v", err)
		}
		b, err := json.MarshalIndent(tm, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if run() != run() {
		t.Error("pipeline output differs between two runs in the same process")
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found walking up from test working directory")
		}
		dir = parent
	}
}

// TestMockExpectationCounting locks the classifier's mock-usage counting: a
// plain builder-style expectation (canned closure) is one MockExpectation with
// no logic block; an expectation whose closure branches/loops is also a
// MockLogicBlock. Both key on the module double (spyStore implements svc.Store)
// and the On(...)-chain shape, without naming any framework.
func TestMockExpectationCounting(t *testing.T) {
	root := moduleRoot(t)
	dir := filepath.Join(root, "internal", "driver", "testdata", "mockfix")
	corpus, err := load.Load(dir, "./...")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	tm, _, err := driver.BuildTestModel(corpus)
	if err != nil {
		t.Fatalf("build test model: %v", err)
	}
	got := map[string][2]int{}
	for _, pkg := range tm.Packages {
		for _, tf := range pkg.Tests {
			got[tf.Name] = [2]int{tf.MockExpectations, tf.MockLogicBlocks}
		}
	}
	if e := got["TestPlainStub"]; e != [2]int{1, 0} {
		t.Errorf("TestPlainStub: expectations/logic = %v, want [1 0]", e)
	}
	if e := got["TestLogicMock"]; e != [2]int{1, 1} {
		t.Errorf("TestLogicMock: expectations/logic = %v, want [1 1]", e)
	}
}
