package helper

import "testing"

// Check is an assert sink defined in a separate package; consumers that call it
// must pick up the classification via an imported Fact.
func Check(t *testing.T, ok bool) { // want Check:"assertsink"
	if !ok {
		t.Fatalf("check failed")
	}
}
