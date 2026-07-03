package p4

import "testing"

func eqi(t *testing.T, got, want int) {
	if got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}

// newHarness conditionally skips the test when its infrastructure is absent, the
// way a testcontainers helper does. The skip is reached only through this local
// helper, not directly in the test body.
func newHarness(t *testing.T) int {
	if !dockerAvailable() {
		t.Skip("docker not available")
	}
	return 1
}

func TestNeedsDocker(t *testing.T) { // want `may be skipped`
	got := newHarness(t)
	eqi(t, got, Compute())
}

func TestPlainUnit(t *testing.T) {
	eqi(t, Compute(), 1)
}
