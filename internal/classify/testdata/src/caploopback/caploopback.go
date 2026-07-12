package caploopback

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestServerURL calls http.Get on its own httptest.Server's URL directly: this
// must classify as Loopback, not Net, since it never leaves the test process.
func TestServerURL(t *testing.T) { // want TestServerURL:"^caps=Loopback$"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ts.Close()
	http.Get(ts.URL)
}

// remoteAddr arrives opaquely (a config value the analyzer cannot resolve to a
// loopback literal or an httptest.Server), so a call using it must stay Net.
var remoteAddr = "http://example.com"

// TestOpaqueAddr passes an address that did not come from an httptest.Server or
// a loopback literal: it stays Net, the open network.
func TestOpaqueAddr(t *testing.T) { // want TestOpaqueAddr:"^caps=Net$"
	http.Get(remoteAddr)
}
