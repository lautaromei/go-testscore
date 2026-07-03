package f1

import "testing"

func eq(t *testing.T, got, want string) {
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestErrorMessage(t *testing.T) {
	err := Do()
	eq(t, err.Error(), "boom") // want `error's string message`
}

func TestValue(t *testing.T) {
	v := Value()
	eq(t, v, "ok")
}
