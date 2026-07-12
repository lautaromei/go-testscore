// Package check is the clean corpus's minimal assertion library, mirroring the
// bad corpus's check package so the classifier sees cross-package assert sinks
// the same way. The clean corpus is analyzed statically (load.Load), never run.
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
