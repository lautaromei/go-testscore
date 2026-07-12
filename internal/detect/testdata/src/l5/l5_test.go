package l5

import "testing"

func TestOversizedSetup(t *testing.T) { // want `obscure what it verifies`
	a1 := 1
	a2 := 2
	a3 := 3
	a4 := 4
	a5 := 5
	a6 := 6
	a7 := 7
	a8 := 8
	a9 := 9
	a10 := 10
	a11 := 11
	a12 := 12
	a13 := 13
	a14 := 14
	a15 := 15
	sum := a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9 + a10 + a11 + a12 + a13 + a14 + a15
	if got := Compute(sum, 0); got != sum {
		t.Fatalf("got %d want %d", got, sum)
	}
}

func TestShortSetup(t *testing.T) {
	if got := Compute(1, 2); got != 3 {
		t.Fatalf("got %d want 3", got)
	}
}

func TestTableDrivenNotFlagged(t *testing.T) {
	cases := []struct {
		a, b, want int
	}{
		{1, 2, 3},
		{2, 3, 5},
		{3, 4, 7},
		{4, 5, 9},
		{5, 6, 11},
		{6, 7, 13},
		{7, 8, 15},
		{8, 9, 17},
		{9, 10, 19},
		{10, 11, 21},
		{11, 12, 23},
		{12, 13, 25},
		{13, 14, 27},
		{14, 15, 29},
		{15, 16, 31},
		{16, 17, 33},
		{17, 18, 35},
	}
	for _, c := range cases {
		if got := Compute(c.a, c.b); got != c.want {
			t.Errorf("Compute(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
