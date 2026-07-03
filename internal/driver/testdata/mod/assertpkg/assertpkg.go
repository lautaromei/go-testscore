// Package assertpkg is a tiny home-grown assertion helper in its own package, so
// its assert-sink Fact must cross a package boundary to reach the test package.
package assertpkg

import "testing"

func Equal(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}
