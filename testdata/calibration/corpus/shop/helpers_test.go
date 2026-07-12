package shop_test

// Deliberate assertion helpers (behavioral checks hidden behind a helper) plus
// the setup-helper trap that must NOT be flagged.

import (
	"testing"

	"example.com/calibcorpus/shop"
	"example.com/calibcorpus/shoptest"
)

// assertSaved hides the save assertions from the test body.
func assertSaved(t *testing.T, repo *shoptest.SpyRepo, id string) {
	t.Helper()
	if len(repo.Saved) != 1 {
		t.Fatalf("saved %d orders, want 1", len(repo.Saved))
	}
	if repo.Saved[0].ID != id {
		t.Errorf("saved order %q, want %q", repo.Saved[0].ID, id)
	}
}

// assertNotified hides the notification assertions from the test body.
func assertNotified(t *testing.T, mailer *shoptest.SpyMailer, buyer string) {
	t.Helper()
	if len(mailer.Sent) == 0 {
		t.Fatalf("no mail sent, want one to %s", buyer)
	}
	if got := mailer.Sent[0]; got[:len(buyer)] != buyer {
		t.Errorf("mail went to %q, want %q", got, buyer)
	}
}

// assertTotal hides the pricing assertion from the test body.
func assertTotal(t *testing.T, o shop.Order, want int) {
	t.Helper()
	if o.Total != want {
		t.Errorf("total %d, want %d", o.Total, want)
	}
}

// mustPlace is fixture setup: it fails only when preparing state errors, so it
// must classify as a setup helper, not an assertion helper.
func mustPlace(t *testing.T, svc *shop.Service, o shop.Order, buyer string) shop.Order {
	t.Helper()
	placed, err := svc.Place(o, buyer)
	if err != nil {
		t.Fatal(err)
	}
	return placed
}

func TestPlaceViaHelpers(t *testing.T) {
	repo, mailer, _, svc := wiring()

	placed := mustPlace(t, svc, shop.Order{ID: "h-1", Items: []string{"a"}}, "eva@example.com")

	assertSaved(t, repo, "h-1")
	assertNotified(t, mailer, "eva@example.com")
	assertTotal(t, placed, 10)
}
