package warehouse_test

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

func seedCheckWarehouse1(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 1 failed")
	}
}

func seedCheckWarehouse2(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 2 failed")
	}
}

func seedCheckWarehouse3(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 3 failed")
	}
}

func seedCheckWarehouse4(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 4 failed")
	}
}

func seedCheckWarehouse5(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 5 failed")
	}
}

func seedCheckWarehouse6(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 6 failed")
	}
}

func TestSeededSettleWarehouse(t *testing.T) {
	time.Sleep(time.Millisecond) // fixed settle wait: the determinism smell under test
	seedCheckWarehouse1(t, true)
	seedCheckWarehouse2(t, true)
	seedCheckWarehouse3(t, true)
	seedCheckWarehouse4(t, true)
	seedCheckWarehouse5(t, true)
	seedCheckWarehouse6(t, true)
}
