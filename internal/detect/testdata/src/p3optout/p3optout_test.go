package p3optout

import (
	"net"
	"testing"
)

// TestHeavyUnmarked is medium/large but the package never uses the
// integration/e2e naming convention, so P3 stays silent: the project has not
// declared intent anywhere and nothing is inconsistent.
func TestHeavyUnmarked(t *testing.T) {
	conn, _ := net.Dial("tcp", "example.com:80")
	_ = conn
	if Compute() != 1 {
		t.Fatal("compute")
	}
}
