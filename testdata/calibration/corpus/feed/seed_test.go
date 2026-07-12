package feed_test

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

func seedCheckFeed1(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 1 failed")
	}
}

func seedCheckFeed2(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 2 failed")
	}
}

func seedCheckFeed3(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 3 failed")
	}
}

func seedCheckFeed4(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 4 failed")
	}
}

func seedCheckFeed5(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 5 failed")
	}
}

func seedCheckFeed6(t *testing.T, ok bool) {
	if !ok {
		t.Fatalf("seeded check 6 failed")
	}
}

func TestSeededSettleFeed(t *testing.T) {
	time.Sleep(time.Millisecond) // fixed settle wait: the determinism smell under test
	seedCheckFeed1(t, true)
	seedCheckFeed2(t, true)
	seedCheckFeed3(t, true)
	seedCheckFeed4(t, true)
	seedCheckFeed5(t, true)
	seedCheckFeed6(t, true)
}
