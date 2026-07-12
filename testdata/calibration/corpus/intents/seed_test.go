package intents_test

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

func seedCheckIntents1(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 1 failed")
	}
}

func seedCheckIntents2(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 2 failed")
	}
}

func seedCheckIntents3(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 3 failed")
	}
}

func seedCheckIntents4(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 4 failed")
	}
}

func seedCheckIntents5(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 5 failed")
	}
}

func seedCheckIntents6(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 6 failed")
	}
}

func TestSeededSettleIntents(t *testing.T) {
	time.Sleep(time.Millisecond) // fixed settle wait: the determinism smell under test
	seedCheckIntents1(t, true)
	seedCheckIntents2(t, true)
	seedCheckIntents3(t, true)
	seedCheckIntents4(t, true)
	seedCheckIntents5(t, true)
	seedCheckIntents6(t, true)
}
