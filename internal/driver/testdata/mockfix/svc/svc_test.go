package svc_test

import (
	"testing"

	"mockfix/svc"
)

// spyStore is a hand-rolled builder-style double: On(name) returns a builder,
// DoReturn(func) injects behavior. It implements svc.Store, so it is a module
// double and its expectation chains count toward mock-usage.
type spyStore struct {
	behaviors map[string]func(string) (int, error)
	cur       string
}

func (m *spyStore) Get(id string) (int, error) { return m.behaviors[m.cur](id) }
func (m *spyStore) On(name string) *spyStore   { m.cur = name; return m }
func (m *spyStore) DoReturn(f func(string) (int, error)) *spyStore {
	if m.behaviors == nil {
		m.behaviors = map[string]func(string) (int, error){}
	}
	m.behaviors[m.cur] = f
	return m
}

// TestPlainStub sets up one plain expectation (canned closure, no logic).
func TestPlainStub(t *testing.T) {
	m := &spyStore{}
	m.On("Get").DoReturn(func(id string) (int, error) { return 1, nil })
	s := svc.New(m)
	got, _ := s.Value("a")
	if got != 1 {
		t.Fatalf("got %d", got)
	}
}

// TestLogicMock reimplements production behavior inside the expectation closure:
// a logic block (branch + loop).
func TestLogicMock(t *testing.T) {
	m := &spyStore{}
	m.On("Get").DoReturn(func(id string) (int, error) {
		if id == "a" {
			return 1, nil
		}
		for i := 0; i < 2; i++ {
			_ = i
		}
		return 2, nil
	})
	s := svc.New(m)
	got, _ := s.Value("a")
	if got != 1 {
		t.Fatalf("got %d", got)
	}
}
