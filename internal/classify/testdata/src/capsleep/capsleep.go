package capsleep

import (
	"testing"

	"sleepdep"
)

// TestWaits picks up CapSleep from an imported package's Fact, not from source
// in this package: cross-package transitive propagation.
func TestWaits(t *testing.T) { // want TestWaits:"^caps=Sleep$"
	sleepdep.Wait()
}
