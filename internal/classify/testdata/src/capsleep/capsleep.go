package capsleep

import (
	"testing"
	"time"

	"sleepdep"
)

// TestWaits does NOT pick up CapSleep from the imported package's Fact: with no
// module boundary (and inside std) a dependency's internal sleep is not a wait
// the test author wrote. Module-internal propagation is covered by the
// calibration corpus golden (retry.Do).
func TestWaits(t *testing.T) {
	sleepdep.Wait()
}

// TestSleepsDirectly reaches the time.Sleep root itself and keeps the capability.
func TestSleepsDirectly(t *testing.T) { // want TestSleepsDirectly:"^caps=Sleep$"
	time.Sleep(time.Millisecond)
}
