// Package check is the corpus's minimal assertion library: enough for the
// classifier to see cross-package assert sinks the way it sees a real one.
package check

import (
	"reflect"
	"testing"
)

// Eq fails the test when got differs from want.
func Eq[T any](t testing.TB, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// NoErr aborts the test on a preparation error.
func NoErr(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
