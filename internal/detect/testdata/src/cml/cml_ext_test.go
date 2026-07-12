package cml_test

import (
	"testing"

	"cml"
)

// builderMock is a hand-rolled builder-style double: On(name) returns a builder
// whose DoReturn(func) injects behavior. It implements cml.Store.
type builderMock struct {
	cur string
	beh map[string]func(string) int
}

func (m *builderMock) Get(id string) int { return m.beh[m.cur](id) }
func (m *builderMock) On(name string) *builderMock {
	m.cur = name
	return m
}
func (m *builderMock) DoReturn(f func(string) int) *builderMock {
	if m.beh == nil {
		m.beh = map[string]func(string) int{}
	}
	m.beh[m.cur] = f
	return m
}

func TestLogicMock(t *testing.T) {
	m := &builderMock{}
	m.On("Get").DoReturn(func(id string) int { // want `mock closure carries logic`
		if id == "a" {
			return 1
		}
		for i := 0; i < 2; i++ {
			_ = i
		}
		return 2
	})
	if cml.New(m).Do("a") != 1 {
		t.Fatal("x")
	}
}

func TestPlainStub(t *testing.T) {
	m := &builderMock{}
	m.On("Get").DoReturn(func(id string) int { return 1 }) // no logic: not flagged
	if cml.New(m).Do("a") != 1 {
		t.Fatal("x")
	}
}
