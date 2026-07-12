package p2

import (
	"net"
	"testing"
)

func eqi(t *testing.T, got, want int) {
	if got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}

func TestNeedsNetwork(t *testing.T) { // want `narrow-scope test requires large`
	conn, _ := net.Dial("tcp", "example.com:80")
	_ = conn
	eqi(t, Compute(), 1)
}

// TestLocalListener talks only to its own loopback listener: explicit
// localhost is CapLoopback (medium), never the narrow x large quadrant.
func TestLocalListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	eqi(t, Compute(), 1)
}

func TestPlainUnit(t *testing.T) {
	eqi(t, Compute(), 1)
}
