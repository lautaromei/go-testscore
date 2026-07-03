package d1

import (
	"testing"
	"time"
)

func eqi(t *testing.T, got, want int) {
	if got != want {
		t.Fatalf("got %d want %d", got, want)
	}
}

func TestSleeps(t *testing.T) { // want `time.Sleep`
	time.Sleep(time.Millisecond)
	eqi(t, Compute(), 1)
}

func TestNoSleep(t *testing.T) {
	eqi(t, Compute(), 1)
}
