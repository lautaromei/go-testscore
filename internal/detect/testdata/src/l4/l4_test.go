package l4

import (
	"errors"
	"testing"
)

func check(t *testing.T, ok bool) { // want `assertion helper`
	if !ok {
		t.Fatal("not ok")
	}
}

// compare hides behavioral value comparisons behind Errorf: an assertion helper.
func compare(t *testing.T, got, want int) { // want `assertion helper`
	if got != want {
		t.Errorf("got %d want %d", got, want)
	}
}

// expectErr asserts that an error occurred: err == nil is a behavioral check,
// not the propagation of a preparation error.
func expectErr(t *testing.T, err error) { // want `assertion helper`
	if err == nil {
		t.Fatal("expected error")
	}
}

// newFixture is a fixture constructor: it fails only when preparation errors,
// so it is setup infrastructure, not an assertion helper.
func newFixture(t *testing.T) int {
	v, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// noErr propagates a preparation error; not an assertion helper.
func noErr(t *testing.T, err error) {
	if err != nil {
		t.Fatal(err)
	}
}

// seed delegates pure error propagation to a sink; the call site carries no
// value to verify, so it stays setup-shaped.
func seed(t *testing.T) {
	noErr(t, errors.New("boom"))
}

// condSkipEnv only skips; skip guards are P4's domain, not assertion helpers.
func condSkipEnv(t *testing.T) {
	if !Ready() {
		t.Skip("environment not ready")
	}
}

// testDo is the delegated body TestDo hands its handle to (lowercase test
// naming convention); it runs the scenario, it does not hide an assertion.
func testDo(t *testing.T, n int) {
	if Do() != true {
		t.Fatalf("Do() = false with n=%d", n)
	}
}

// runModes stands in for net/http's run(t, body) runner.
func runModes(t *testing.T, body func(t *testing.T, n int)) {
	body(t, 1)
	body(t, 2)
}

// scenario is passed as a value to a runner alongside the handle: a delegated
// test body even without the naming convention.
func scenario(t *testing.T, n int) {
	if Do() != true {
		t.Fatalf("scenario failed with n=%d", n)
	}
}

func TestThing(t *testing.T) {
	check(t, Do())
	compare(t, 1, 1)
	expectErr(t, errors.New("x"))
	_ = newFixture(t)
	seed(t)
	condSkipEnv(t)
	testDo(t, 0)
	runModes(t, scenario)
}
