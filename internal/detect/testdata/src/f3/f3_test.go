package f3

import (
	"reflect"
	"testing"
)

func TestDeepEqual(t *testing.T) { // want `reflect\.DeepEqual`
	got := Compute()
	want := Point{X: 1, Y: 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestFieldCompare(t *testing.T) {
	got := Compute()
	if got.X != 1 || got.Y != 2 {
		t.Fatalf("got %v want {1 2}", got)
	}
}
