// Package warehouse syncs inventory against a backing store that tests reach
// through container-provided infrastructure.
package warehouse

import "os"

// Inventory tracks stock counts.
type Inventory struct {
	counts map[string]int
}

func NewInventory() *Inventory { return &Inventory{counts: map[string]int{}} }

func (i *Inventory) Add(sku string, n int) { i.counts[sku] += n }

func (i *Inventory) Count(sku string) int { return i.counts[sku] }

// DockerAvailable probes the container runtime the integration suite needs.
func DockerAvailable() bool { return os.Getenv("DOCKER_HOST") != "" }
