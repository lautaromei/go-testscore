package feed_test

// Two small/narrow unit tests plus one honest large/broad end-to-end test: it
// reaches the real network (http.Get -> large) and drives the module's HTTP
// adapter (ServeHTTP -> broad), so it lands in the large/broad quadrant without
// being a narrow-scope test that reaches the network (no P2 trap).

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/cleancorpus/check"
	"example.com/cleancorpus/feed"
)

func TestMergeCombines(t *testing.T) {
	got := feed.Merge([]string{"a"}, []string{"b", "c"})

	check.Eq(t, len(got), 3)
}

func TestMergeEmpty(t *testing.T) {
	got := feed.Merge(nil, nil)

	check.Eq(t, len(got), 0)
}

func TestFeedEndToEnd(t *testing.T) {
	if resp, err := http.Get("http://feed.invalid/health"); err == nil {
		_ = resp.Body.Close()
	}

	h := feed.NewHandler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/feed", nil)

	h.ServeHTTP(rec, req)

	check.Eq(t, rec.Code, http.StatusOK)
}
