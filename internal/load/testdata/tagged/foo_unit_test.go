//go:build unit

package foo

import "testing"

func TestAddUnit(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatalf("Add(1,2) = %d, want 3", Add(1, 2))
	}
}
