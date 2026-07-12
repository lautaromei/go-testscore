package l8

import "testing"

// checkSum is an assert-sink helper that never calls t.Helper(): a failure
// inside it points at this line instead of its caller's.
func checkSum(t *testing.T, a, b, want int) { // want `does not call t\.Helper`
	if got := Compute(a, b); got != want {
		t.Fatalf("Compute(%d,%d) = %d, want %d", a, b, got, want)
	}
}

// checkSumMarked is the same helper, correctly marked.
func checkSumMarked(t *testing.T, a, b, want int) {
	t.Helper()
	if got := Compute(a, b); got != want {
		t.Fatalf("Compute(%d,%d) = %d, want %d", a, b, got, want)
	}
}

// testingT is a narrow assertion handle, like testify's TestingT or gomock's
// TestReporter: it exposes a failure method but not Helper().
type testingT interface {
	Errorf(format string, args ...any)
	FailNow()
}

// checkViaIface marks itself through the guarded idiom used when the handle is a
// narrow interface without Helper(). It must NOT be flagged.
func checkViaIface(t testingT, a, b, want int) {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}
	if got := Compute(a, b); got != want {
		t.Errorf("Compute(%d,%d) = %d, want %d", a, b, got, want)
	}
}

// checkViaIfaceUnmarked is the same narrow-handle helper without the guard: the
// interface path must still flag a genuine missing marker.
func checkViaIfaceUnmarked(t testingT, a, b, want int) { // want `does not call t\.Helper`
	if got := Compute(a, b); got != want {
		t.Errorf("Compute(%d,%d) = %d, want %d", a, b, got, want)
	}
}

func TestSum(t *testing.T) {
	checkSum(t, 1, 2, 3)
	checkSumMarked(t, 1, 2, 3)
	checkViaIface(t, 1, 2, 3)
	checkViaIfaceUnmarked(t, 1, 2, 3)
}

// TestDirectFailure is the entrypoint itself; a failure here already points
// at the right place, so it is exempt even though it fails directly.
func TestDirectFailure(t *testing.T) {
	if got := Compute(1, 2); got != 3 {
		t.Fatalf("got %d want 3", got)
	}
}
