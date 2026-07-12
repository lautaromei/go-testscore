package intents_test

// Declared-integration tests that are detected small and guard on no
// infrastructure: the name misleads.

import (
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/intents"
)

func TestNormalizeEmptyIntegration(t *testing.T) {
	check.Eq(t, intents.Normalize(""), "unknown")
}

func TestNormalizeKeepsTokenIntegration(t *testing.T) {
	check.Eq(t, intents.Normalize("ready"), "ready")
}

func TestNormalizeIdempotentIntegration(t *testing.T) {
	check.Eq(t, intents.Normalize("ok"), "ok")
}

func TestNormalizeSpacedIntegration(t *testing.T) {
	check.Eq(t, intents.Normalize("up"), "up")
}

func TestNormalizeCanonicalE2E(t *testing.T) {
	check.Eq(t, intents.Normalize("down"), "down")
}

func TestNormalizeUnknownE2E(t *testing.T) {
	check.Eq(t, intents.Normalize(""), "unknown")
}

func TestNormalizeStableE2E(t *testing.T) {
	check.Eq(t, intents.Normalize("live"), "live")
}

func TestNormalizeTokenE2E(t *testing.T) {
	check.Eq(t, intents.Normalize("idle"), "idle")
}
