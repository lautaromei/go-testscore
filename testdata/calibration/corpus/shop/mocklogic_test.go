package shop_test

// Seeded mock-logic violation for calibration: a builder-style double whose
// expectation closure reimplements production behavior (branches + loop) instead
// of returning a canned value — the smell mock-logic (coupling) exists to catch.

import "testing"

type seedLookupMock struct {
	cur string
	beh map[string]func(string) int
}

func (m *seedLookupMock) On(name string) *seedLookupMock { m.cur = name; return m }
func (m *seedLookupMock) DoReturn(f func(string) int) *seedLookupMock {
	if m.beh == nil {
		m.beh = map[string]func(string) int{}
	}
	m.beh[m.cur] = f
	return m
}

func TestSeededMockLogic(t *testing.T) {
	m := &seedLookupMock{}
	m.On("Lookup").DoReturn(func(id string) int {
		if id == "a" {
			return 1
		}
		for i := 0; i < 2; i++ {
			_ = i
		}
		return 2
	})
	if m.beh["Lookup"]("a") != 1 {
		t.Fatal("seed")
	}
}
