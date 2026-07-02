package a

import (
	"testing"

	"helper"
)

// direct sink: calls a testing.TB failure method directly.
func check(t *testing.T, got, want int) { // want check:"assertsink"
	if got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}

// indirect sink: delegates to a local sink, passing along its own t.
func indirect(t *testing.T, got int) { // want indirect:"assertsink"
	check(t, got, 0)
}

// remote sink: delegates to a sink defined in another package (imported Fact).
func remote(t *testing.T) { // want remote:"assertsink"
	helper.Check(t, true)
}

// not a sink: takes *testing.T for setup but never fails the test.
func setup(t *testing.T) int {
	_ = t
	return 42
}

// not a sink: no testing handle at all.
func add(x, y int) int {
	return x + y
}
