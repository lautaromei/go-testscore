package shop_test

// Deliberate deepequal-assert violation for the calibration corpus.

import (
	"reflect"
	"testing"

	"example.com/calibcorpus/shop"
)

func TestPlaceReturnsExpectedOrder(t *testing.T) {
	_, _, _, svc := wiring()

	got, err := svc.Place(shop.Order{ID: "o-300", Items: []string{"book"}}, "dee@example.com")
	if err != nil {
		t.Fatal(err)
	}

	want := shop.Order{ID: "o-300", Items: []string{"book"}, Total: 10}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Place() = %#v, want %#v", got, want)
	}
}
