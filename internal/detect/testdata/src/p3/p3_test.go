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
// with no integration marker: an undeclared integration test.
func TestFetchesRemote(t *testing.T) { // want `not marked integration`
	conn, _ := net.Dial("tcp", "example.com:80")
	_ = conn
	eqi(t, Compute(), 1)
}

func TestPlainUnit(t *testing.T) {
	eqi(t, Compute(), 1)
}
