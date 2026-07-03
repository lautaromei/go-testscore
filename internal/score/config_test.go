package score_test

import (
	"testing"

	"github.com/lautaromei/testscore/internal/score"
)

func TestDefaultConfigIsStableAndUsable(t *testing.T) {
	a, sumA, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	b, sumB, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if sumA == "" || sumA != sumB {
		t.Fatalf("checksums differ: %q %q", sumA, sumB)
	}
	if a != b || a.Weight("error-string-compare") <= 0 {
		t.Fatalf("bad defaults: %+v", a)
	}
}
