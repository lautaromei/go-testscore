package duckhandle

// tHandle mirrors the shape of common third-party "TestingT" interfaces
// (testify's require.TestingT, gocheck, gomega, ...): a duck-typed testing
// handle that *testing.T satisfies structurally. It deliberately does not
// import "testing", matching how those libraries define their own interface
// to avoid coupling to the stdlib package.
type tHandle interface {
	Errorf(format string, args ...interface{})
	FailNow()
}

// RequireTrue is an assert sink defined entirely in terms of the duck-typed
// handle above; no *testing.T ever appears in this package.
func RequireTrue(t tHandle, ok bool) { // want RequireTrue:"assertsink"
	if !ok {
		t.Errorf("want true")
		t.FailNow()
	}
}

// notAHandle has a same-named Fail method with an incompatible shape (it
// returns a value, and takes an argument), so it must not be mistaken for a
// testing handle by name alone.
type notAHandle interface {
	Fail(reason string) error
}

// Ignore is not an assert sink: its "handle" parameter's Fail method does not
// match testing.T's shape, so it never becomes reachable as a root failure.
func Ignore(n notAHandle) {
	_ = n
}
