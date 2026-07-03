package c1_test

import (
	"testing"

	"c1"
)

// spyStore is a local test double for c1.Store that records its calls.
type spyStore struct {
	calls []string
}

func (s *spyStore) Get(id string) int {
	s.calls = append(s.calls, id)
	return 1
}

func (s *spyStore) Calls() []string { return s.calls }

func eqi(t *testing.T, got, want int) {
	if got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}

func eqs(t *testing.T, got, want string) {
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestInteractionHeavy(t *testing.T) { // want `interactions much more than state`
	s := &spyStore{}
	svc := c1.New(s)
	svc.Do("a")
	svc.Do("b")
	eqi(t, len(s.Calls()), 2)
	eqs(t, s.Calls()[0], "a")
	eqs(t, s.Calls()[1], "b")
}

func TestBalanced(t *testing.T) {
	s := &spyStore{}
	svc := c1.New(s)
	got := svc.Do("a")
	eqi(t, got, 1)
	eqi(t, len(s.Calls()), 1)
}
