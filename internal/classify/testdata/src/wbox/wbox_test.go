package wbox // want "sut: pkg=wbox whitebox=true"

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatalf("bad")
	}
}
