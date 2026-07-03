package captmp

import (
	"os"
	"testing"
)

// TestTemp writes under t.TempDir(): the FS exception applies, so no CapFS and
// no Fact is exported for it.
func TestTemp(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(dir+"/f", nil, 0o600)
}

// TestData reads a path under testdata/: literal exception applies, no CapFS.
func TestData(t *testing.T) {
	_, _ = os.ReadFile("testdata/fixture.json")
	_ = t
}

// TestReal writes outside any exempt location: CapFS is recorded.
func TestReal(t *testing.T) { // want TestReal:"^caps=FS$"
	_ = os.WriteFile("/var/tmp/real", nil, 0o600)
	_ = t
}
