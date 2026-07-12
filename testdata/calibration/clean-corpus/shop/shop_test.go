package shop_test

// State-first unit tests: doubles are wired (coupling applicable) but the tests
// assert on the SUT's return values, not on double state, so the
// interaction-ratio rule stays quiet. Small size, narrow scope.

import (
	"errors"
	"testing"

	"example.com/cleancorpus/check"
	"example.com/cleancorpus/shop"
	"example.com/cleancorpus/shoptest"
)

func wiring() (*shoptest.SpyRepo, *shoptest.SpyMailer, *shoptest.SpyAuditor, *shop.Service) {
	repo := &shoptest.SpyRepo{Orders: map[string]shop.Order{}}
	mailer := &shoptest.SpyMailer{}
	auditor := &shoptest.SpyAuditor{}
	return repo, mailer, auditor, shop.New(repo, mailer, auditor)
}

func TestPlaceComputesTotal(t *testing.T) {
	_, _, _, svc := wiring()

	placed, err := svc.Place(shop.Order{ID: "s-1", Items: []string{"a", "b"}}, "amy@example.com")

	check.NoErr(t, err)
	check.Eq(t, placed.Total, 20)
}

func TestPlaceReturnsID(t *testing.T) {
	_, _, _, svc := wiring()

	placed, err := svc.Place(shop.Order{ID: "s-2", Items: []string{"a"}}, "ben@example.com")

	check.NoErr(t, err)
	check.Eq(t, placed.ID, "s-2")
}

func TestPlaceRejectsEmptyOrder(t *testing.T) {
	_, _, _, svc := wiring()

	_, err := svc.Place(shop.Order{ID: "s-3"}, "cal@example.com")

	check.Eq(t, errors.Is(err, shop.ErrEmptyOrder), true)
}

func TestPlaceKeepsSingleItem(t *testing.T) {
	_, _, _, svc := wiring()

	placed, err := svc.Place(shop.Order{ID: "s-4", Items: []string{"x"}}, "dot@example.com")

	check.NoErr(t, err)
	check.Eq(t, placed.Items[0], "x")
}

func TestPlaceTotalScalesWithItems(t *testing.T) {
	_, _, _, svc := wiring()

	placed, err := svc.Place(shop.Order{ID: "s-5", Items: []string{"a", "b", "c"}}, "eve@example.com")

	check.NoErr(t, err)
	check.Eq(t, placed.Total, 30)
}
