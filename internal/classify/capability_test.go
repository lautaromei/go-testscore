package classify_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lautaromei/testscore/internal/classify"
)

func TestCapability(t *testing.T) {
	dir := analysistest.TestData()
	analysistest.Run(t, dir, classify.Capability, "capdb", "sleepdep", "capsleep", "captmp", "caploopback")
}

func TestParseCapabilityOverrides(t *testing.T) {
	data := []byte("example.com/opaque:\n  - DB\n  - FS\nexample.com/net:\n  - Net\n")
	got, err := classify.ParseCapabilityOverrides(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got["example.com/opaque"] != classify.CapDB|classify.CapFS {
		t.Errorf("opaque caps = %v, want DB|FS", got["example.com/opaque"])
	}
	if got["example.com/net"] != classify.CapNet {
		t.Errorf("net caps = %v, want Net", got["example.com/net"])
	}

	if _, err := classify.ParseCapabilityOverrides([]byte("x:\n  - Bogus\n")); err == nil {
		t.Errorf("expected error for unknown capability name")
	}
}
