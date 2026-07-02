package load

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// corpusDir resolves the sibling testigo-usage module used as the golden corpus.
func corpusDir(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// thisFile = <root>/testscore/internal/load/load_test.go
	dir := filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "testigo-usage")
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return abs
}

func TestLoad_NormalizesTestVariants(t *testing.T) {
	dir := corpusDir(t)
	if _, err := filepath.Glob(filepath.Join(dir, "go.mod")); err != nil {
		t.Skipf("corpus not available at %s: %v", dir, err)
	}

	corpus, err := Load(dir, "./...")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(corpus.Pkgs) == 0 {
		t.Skipf("no packages loaded from %s (corpus not present)", dir)
	}

	// (a) no synthetic .test variant survives.
	for _, p := range corpus.Pkgs {
		if strings.HasSuffix(p.PkgPath, ".test") {
			t.Errorf("synthetic .test variant present: %s", p.ID)
		}
		if p.Name == "main" && strings.HasSuffix(p.ID, ".test") {
			t.Errorf("synthetic test-main present: %s", p.ID)
		}
	}

	// (b) internal/auctions appears exactly once. Its tests live in the
	// external package auctions_test, so no auctions [auctions.test] variant
	// exists and the single surviving entry is the plain package.
	const auctionsPath = "github.com/lautaromei/testigo-usage/internal/auctions"
	if got := countPkgPath(corpus, auctionsPath); got != 1 {
		t.Errorf("internal/auctions appears %d times, want 1", got)
	}

	// The dedup logic must actually fire: auctiontest has internal (white-box)
	// tests, so it yields a bare variant and a bracketed one. Only the
	// bracketed variant (carrying the test syntax) must survive.
	const auctiontestPath = auctionsPath + "/auctiontest"
	if got := countPkgPath(corpus, auctiontestPath); got != 1 {
		t.Fatalf("internal/auctions/auctiontest appears %d times, want 1", got)
	}
	for _, p := range corpus.Pkgs {
		if p.PkgPath == auctiontestPath && p.ID == p.PkgPath {
			t.Errorf("surviving auctiontest is the bare variant %q; bracketed one should win", p.ID)
		}
	}

	// (c) two calls return exactly the same slice of IDs.
	corpus2, err := Load(dir, "./...")
	if err != nil {
		t.Fatalf("Load (2nd): %v", err)
	}
	ids1 := ids(corpus)
	ids2 := ids(corpus2)
	if len(ids1) != len(ids2) {
		t.Fatalf("id count differs: %d vs %d", len(ids1), len(ids2))
	}
	for i := range ids1 {
		if ids1[i] != ids2[i] {
			t.Errorf("id[%d] differs: %q vs %q", i, ids1[i], ids2[i])
		}
	}
}

func countPkgPath(c *Corpus, path string) int {
	n := 0
	for _, p := range c.Pkgs {
		if p.PkgPath == path {
			n++
		}
	}
	return n
}

func ids(c *Corpus) []string {
	out := make([]string, len(c.Pkgs))
	for i, p := range c.Pkgs {
		out[i] = p.ID
	}
	return out
}
