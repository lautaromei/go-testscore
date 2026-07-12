package p4

import (
	"runtime"
	"testing"
)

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

// skipAlways skips unconditionally; the call site's guard decides the class.
func skipAlways(t *testing.T) {
	t.Skip("no docker")
}

func TestNeedsDocker(t *testing.T) { // want `may be skipped`
	got := newHarness(t)
	eqi(t, got, Compute())
}

// TestGuardedHelper reaches an unconditional skip helper behind an
// infrastructure guard: conditional phantom coverage.
func TestGuardedHelper(t *testing.T) { // want `may be skipped`
	if !dockerAvailable() {
		skipAlways(t)
	}
	eqi(t, Compute(), 1)
}

func TestPlainUnit(t *testing.T) {
	eqi(t, Compute(), 1)
}

// TestShortProfile skips under testing.Short(): a declared suite profile, not
// phantom coverage.
func TestShortProfile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode")
	}
	eqi(t, Compute(), 1)
}

// TestPlatformGuard skips on an unsupported platform: an intentional
// restriction, not phantom coverage.
func TestPlatformGuard(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("not supported on plan9")
	}
	eqi(t, Compute(), 1)
}

// TestBenchmarkSkip exercises SkipNow on the inner *testing.B of a
// testing.Benchmark closure; aborting that closure does not skip this test.
func TestBenchmarkSkip(t *testing.T) {
	testing.Benchmark(func(b *testing.B) {
		if b.N > 1 {
			b.SkipNow()
		}
	})
	eqi(t, Compute(), 1)
}
