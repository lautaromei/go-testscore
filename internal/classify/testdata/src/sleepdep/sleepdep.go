package sleepdep

import "time"

// Wait reaches the time.Sleep root; its Fact crosses into importing packages.
func Wait() { // want Wait:"^caps=Sleep$"
	time.Sleep(0)
}
