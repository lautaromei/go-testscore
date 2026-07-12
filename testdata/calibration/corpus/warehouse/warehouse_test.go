package warehouse_test

// Deliberate phantom-coverage skips (infrastructure probes) plus the declared
// short/platform profile traps that must NOT be flagged.

import (
	"runtime"
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/warehouse"
)

// newStoreHarness stands in for a testcontainers helper: it skips the test
// when the container runtime is absent.
func newStoreHarness(t *testing.T) *warehouse.Inventory {
	t.Helper()
	if !warehouse.DockerAvailable() {
		t.Skip("docker not available")
	}
	return warehouse.NewInventory()
}

func TestSyncStoresCounts(t *testing.T) {
	inv := newStoreHarness(t)

	inv.Add("sku-1", 3)

	check.Eq(t, inv.Count("sku-1"), 3)
}

func TestSyncAccumulates(t *testing.T) {
	inv := newStoreHarness(t)

	inv.Add("sku-2", 1)
	inv.Add("sku-2", 2)

	check.Eq(t, inv.Count("sku-2"), 3)
}

func TestSyncMissingSKU(t *testing.T) {
	if !warehouse.DockerAvailable() {
		t.Skip("docker not available")
	}
	inv := warehouse.NewInventory()

	check.Eq(t, inv.Count("ghost"), 0)
}

func TestSyncSeparateSKUs(t *testing.T) {
	if !warehouse.DockerAvailable() {
		t.Skip("integration store unavailable")
	}
	inv := warehouse.NewInventory()

	inv.Add("a", 1)
	inv.Add("b", 2)

	check.Eq(t, inv.Count("a"), 1)
	check.Eq(t, inv.Count("b"), 2)
}

// TestSyncLongRun declares the short profile: not phantom coverage.
func TestSyncLongRun(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode")
	}
	inv := warehouse.NewInventory()
	for i := 0; i < 1000; i++ {
		inv.Add("bulk", 1)
	}

	check.Eq(t, inv.Count("bulk"), 1000)
}

// TestSyncPlatformSpecific restricts the platform: not phantom coverage.
func TestSyncPlatformSpecific(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("path semantics differ on windows")
	}
	inv := warehouse.NewInventory()
	inv.Add("posix", 1)

	check.Eq(t, inv.Count("posix"), 1)
}
