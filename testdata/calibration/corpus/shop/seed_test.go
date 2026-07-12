package shop_test

// Seeded calibration violations, kept SUT-free so they lower every package's
// determinism and legibility uniformly (see calibration-plan.md, Fase 14.7 anchor
// resolution). Concentrating violations in one package left the module bad score
// diluted upward by the power mean; one dense seed per package makes rawBad low
// enough — and clearly worse than real code — to resolve the anchors. The sleep is
// D1 (determinism); each unmarked assert-sink helper is L8 (legibility).

import (
	"testing"
	"time"
)

func seedCheckShop1(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 1 failed")
	}
}

func seedCheckShop2(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 2 failed")
	}
}

func seedCheckShop3(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 3 failed")
	}
}

func seedCheckShop4(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 4 failed")
	}
}

func seedCheckShop5(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 5 failed")
	}
}

func seedCheckShop6(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 6 failed")
	}
}

func TestSeededSettleShop(t *testing.T) {
	time.Sleep(time.Millisecond) // fixed settle wait: the determinism smell under test
	seedCheckShop1(t, true)
	seedCheckShop2(t, true)
	seedCheckShop3(t, true)
	seedCheckShop4(t, true)
	seedCheckShop5(t, true)
	seedCheckShop6(t, true)
}
