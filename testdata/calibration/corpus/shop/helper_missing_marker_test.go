package shop_test

// Deliberate helper-missing-marker violation for the calibration corpus: a
// named helper that can fail the test but never calls t.Helper(), so a
// failure inside it points at this file instead of its caller's.

import (
	"testing"

	"example.com/calibcorpus/shop"
	"example.com/calibcorpus/shoptest"
)

func requireSaved(t *testing.T, repo *shoptest.SpyRepo, id string) {
	if len(repo.Saved) == 0 || repo.Saved[0].ID != id {
		t.Fatalf("saved order %v, want id %q", repo.Saved, id)
	}
}

func TestPlaceUsesUnmarkedHelper(t *testing.T) {
	repo, _, _, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "o-400", Items: []string{"book"}}, "eve@example.com")
	if err != nil {
		t.Fatal(err)
	}
	requireSaved(t, repo, "o-400")
}
