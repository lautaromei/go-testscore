// Package feed merges syndication items and exposes an HTTP handler, giving the
// corpus one legitimate large/broad end-to-end test.
package feed

import "net/http"

// Merge concatenates two item lists, preserving order.
func Merge(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)
	return out
}

// Handler serves the merged feed over HTTP.
type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
