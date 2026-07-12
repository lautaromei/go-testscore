package pricing_test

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

func seedCheckPricing1(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 1 failed")
	}
}

func seedCheckPricing2(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 2 failed")
	}
}

func seedCheckPricing3(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 3 failed")
	}
}

func seedCheckPricing4(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 4 failed")
	}
}

func seedCheckPricing5(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 5 failed")
	}
}

func seedCheckPricing6(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 6 failed")
	}
}

func TestSeededSettlePricing(t *testing.T) {
	time.Sleep(time.Millisecond) // fixed settle wait: the determinism smell under test
	seedCheckPricing1(t, true)
	seedCheckPricing2(t, true)
	seedCheckPricing3(t, true)
	seedCheckPricing4(t, true)
	seedCheckPricing5(t, true)
	seedCheckPricing6(t, true)
}
