package shop_test

// Deliberate oversized-setup violation for the calibration corpus: the test
// below buries its single assertion under fixture plumbing that belongs in a
// builder or shared helper.

import (
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/shop"
)

func TestPlaceWithPrefilledCatalog(t *testing.T) {
	repo, _, _, svc := wiring()

	repo.Orders["o-100"] = shop.Order{ID: "o-100", Items: []string{"book"}, Total: 10}
	repo.Orders["o-101"] = shop.Order{ID: "o-101", Items: []string{"pen"}, Total: 10}
	repo.Orders["o-102"] = shop.Order{ID: "o-102", Items: []string{"paper"}, Total: 10}

	var items []string
	items = append(items, "book")
	items = append(items, "pen")
	items = append(items, "paper")
	items = append(items, "stapler")
	items = append(items, "folder")

	buyer := "carol@example.com"
	order := shop.Order{
		ID:    "o-200",
		Items: items,
	}

	_, err := svc.Place(order, buyer)

	check.NoErr(t, err)
}
