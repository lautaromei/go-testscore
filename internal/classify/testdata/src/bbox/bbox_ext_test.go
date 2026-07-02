package bbox_test // want "sut: pkg=bbox whitebox=false"

import (
	"testing"

	"bbox"
)

func TestMul(t *testing.T) {
	if bbox.Mul(2, 3) != 6 {
		t.Fatalf("bad")
	}
}
