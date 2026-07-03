package calc_test

import (
	"testing"

	"example.com/calcmod/assertpkg"
	"example.com/calcmod/calc"
	"example.com/calcmod/calctest"
)

func TestTotalDoublesStoredValue(t *testing.T) {
	store := calctest.NewStore(map[string]int{"x": 5})
	svc := calc.New(store)

	got := svc.Total("x")

	assertpkg.Equal(t, got, 10)
	assertpkg.Equal(t, len(store.Calls()), 1)
}
