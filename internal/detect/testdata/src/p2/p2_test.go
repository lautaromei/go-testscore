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

func TestPlainUnit(t *testing.T) {
	eqi(t, Compute(), 1)
}
