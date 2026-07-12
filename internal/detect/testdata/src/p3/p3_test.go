package p3

import (
	"net"
	"testing"
)

func eqi(t *testing.T, got, want int) {
	if got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}

// TestFetchesRemote reaches the network (large) but lives in a plainly named file
// with no integration marker: an undeclared integration test in a package that
// does use the convention (see TestComputeE2E).
func TestFetchesRemote(t *testing.T) { // want `not marked integration`
	conn, _ := net.Dial("tcp", "example.com:80")
	_ = conn
	eqi(t, Compute(), 1)
}

// TestComputeE2E declares e2e intent but is detected small with no
// infrastructure guard: the name misleads. It also opts the package into the
// naming convention.
func TestComputeE2E(t *testing.T) { // want `declared integration/e2e`
	eqi(t, Compute(), 1)
}

// TestLocalServer talks to an explicitly loopback address: medium size (its
// server is self-contained), still heavy and unmarked in a package using the
// convention, so it is reported.
func TestLocalServer(t *testing.T) { // want `not marked integration`
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	eqi(t, Compute(), 1)
}

func TestPlainUnit(t *testing.T) {
	eqi(t, Compute(), 1)
}
