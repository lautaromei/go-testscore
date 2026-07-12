// Package intents classifies user intents with a pure parser plus a
// database-backed lookup, giving the corpus a third medium integration test.
package intents

import (
	"database/sql"
	"strings"
)

// Parse returns the leading verb of a command, or "unknown".
func Parse(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return "unknown"
	}
	return strings.ToLower(strings.Fields(cmd)[0])
}

// Count returns the number of stored intents of a kind.
func Count(db *sql.DB, kind string) (int, error) {
	var n int
	if err := db.QueryRow("SELECT count(*) FROM intents WHERE kind = ?", kind).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
