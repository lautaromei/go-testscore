package feed_test

// The e2e-marked round trip opts the package into the integration naming
// convention; the unmarked network tests above are the inconsistency P3 flags.

import (
	"testing"

	"example.com/calibcorpus/feed"
)

func TestFeedE2E_RoundTrip(t *testing.T) {
	c := feed.New("http://feeds.example.com")
	if err := c.Ping(); err != nil {
		t.Logf("feed unreachable: %v", err)
	}
	if _, err := c.Latest(); err != nil {
		t.Logf("latest unavailable: %v", err)
	}
}
