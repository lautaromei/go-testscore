package shop_test

// Realistic state-first tests: the traps that must NOT trigger the
// interaction-ratio rule.

import (
	"errors"
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/shop"
)

func TestPlaceComputesTotal(t *testing.T) {
	_, _, _, svc := wiring()

	placed, err := svc.Place(shop.Order{ID: "s-1", Items: []string{"a", "b"}}, "amy@example.com")

	check.NoErr(t, err)
	check.Eq(t, placed.Total, 20)
	check.Eq(t, placed.ID, "s-1")
}

func TestPlaceRejectsEmptyOrder(t *testing.T) {
	_, _, _, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "s-2"}, "ben@example.com")

	check.Eq(t, errors.Is(err, shop.ErrEmptyOrder), true)
}

func TestCancelUnknownOrderFails(t *testing.T) {
	_, _, _, svc := wiring()

	err := svc.Cancel("missing", "cal@example.com")

	check.Eq(t, err != nil, true)
}

func TestPlaceKeepsItems(t *testing.T) {
	repo, _, _, svc := wiring()

	placed, err := svc.Place(shop.Order{ID: "s-3", Items: []string{"x"}}, "dot@example.com")

	check.NoErr(t, err)
	check.Eq(t, placed.Items[0], "x")
	check.Eq(t, repo.Saved[0].Items[0], "x")
}
