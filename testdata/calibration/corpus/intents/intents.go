// Package intents exposes a tiny HTTP status endpoint; its tests exercise the
// integration naming convention in both directions.
package intents

import (
	"fmt"
	"net/http"
)

// Handler answers with the service status.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})
}

// Normalize trims a status token to its canonical form.
func Normalize(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
