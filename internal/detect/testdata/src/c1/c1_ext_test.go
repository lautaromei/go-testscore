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

// mockStore verifies interactions the testify/gomock way: through a method on
// the double itself (AssertGot), not by passing a recorded-state field to an
// assert helper. The value under verification never appears as an argument, so
// only the receiver's double type reveals this as an interaction assertion.
type mockStore struct {
	got []string
}

func (m *mockStore) Get(id string) int {
	m.got = append(m.got, id)
	return 1
}

func (m *mockStore) AssertGot(t *testing.T, id string) {
	t.Helper()
	for _, g := range m.got {
		if g == id {
			return
		}
	}
	t.Fatalf("expected Get(%s)", id)
}

func TestInteractionsViaReceiver(t *testing.T) { // want `interactions much more than state`
	m := &mockStore{}
	svc := c1.New(m)
	svc.Do("a")
	svc.Do("b")
	m.AssertGot(t, "a")
	m.AssertGot(t, "b")
	m.AssertGot(t, "a")
}
