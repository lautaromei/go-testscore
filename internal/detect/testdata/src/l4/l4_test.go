package l4

import "testing"

func check(t *testing.T, ok bool) { // want `assertion helper`
	if !ok {
		t.Fatal("not ok")
	}
}

func TestThing(t *testing.T) {
	check(t, Do())
}
