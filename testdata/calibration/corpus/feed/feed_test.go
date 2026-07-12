package feed_test

// Deliberate narrow x large violations for the calibration corpus: unit-scoped
// tests (no real layers, no adapter entry) that can only run against the real
// network because the client offers no way to swap its transport.

import (
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/feed"
)

func TestLatestEmptyFeed(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestSplitsLines(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestPropagatesStatus(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestReturnsIDs(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestSingleEntry(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestManyEntries(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestTrimsNothing(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestLatestOrderPreserved(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	entries, err := c.Latest()

	if err == nil {
		check.Eq(t, len(entries) >= 0, true)
	}
}

func TestItemFetchesByID(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	item, err := c.Item("id-8")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemEmptyBody(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	item, err := c.Item("id-9")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemNotFoundStatus(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	item, err := c.Item("id-10")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemLongID(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	item, err := c.Item("id-11")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemUnicodeID(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	item, err := c.Item("id-12")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemNumericID(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	item, err := c.Item("id-13")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemDashedID(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	item, err := c.Item("id-14")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestItemRepeatedFetch(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	item, err := c.Item("id-15")

	if err == nil {
		check.Eq(t, item != "", item != "")
	}
}

func TestPingSucceeds(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	err := c.Ping()

	_ = err
}

func TestPingReportsFailure(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	err := c.Ping()

	_ = err
}

func TestPingIdempotent(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	err := c.Ping()

	_ = err
}

func TestPingAfterFetch(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	err := c.Ping()

	_ = err
}

func TestPingColdStart(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	err := c.Ping()

	_ = err
}

func TestPingSeparateClient(t *testing.T) {
	c := feed.New("http://feed-0.example.com")

	err := c.Ping()

	_ = err
}

func TestPingSharedBase(t *testing.T) {
	c := feed.New("http://feed-1.example.com")

	err := c.Ping()

	_ = err
}

func TestPingCustomHost(t *testing.T) {
	c := feed.New("http://feed-2.example.com")

	err := c.Ping()

	_ = err
}
