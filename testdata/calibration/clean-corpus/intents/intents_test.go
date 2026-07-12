package intents_test

// One small/narrow unit test plus one medium integration test opening a
// database handle (database/sql -> medium size).

import (
	"database/sql"
	"testing"

	"example.com/cleancorpus/check"
	"example.com/cleancorpus/intents"
)

func TestParseVerb(t *testing.T) {
	check.Eq(t, intents.Parse("  Place order  "), "place")
	check.Eq(t, intents.Parse(""), "unknown")
}

func TestCountIntegration(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://localhost/intents?sslmode=disable")
	check.NoErr(t, err)
	defer func() { _ = db.Close() }()

	n, err := intents.Count(db, "place")
	check.NoErr(t, err)
	check.Eq(t, n >= 0, true)
}
