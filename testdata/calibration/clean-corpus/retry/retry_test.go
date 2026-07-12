package retry_test

// Two small/narrow unit tests plus one medium integration test that opens a
// database handle (database/sql -> medium size). The corpus is analyzed
// statically, never executed, so the driverless handle is fine.

import (
	"database/sql"
	"errors"
	"testing"

	"example.com/cleancorpus/check"
	"example.com/cleancorpus/retry"
)

func TestDoSucceedsFirstTry(t *testing.T) {
	calls := 0
	err := retry.Do(3, func() error { calls++; return nil })

	check.NoErr(t, err)
	check.Eq(t, calls, 1)
}

func TestDoReturnsLastError(t *testing.T) {
	want := errors.New("boom")
	err := retry.Do(2, func() error { return want })

	check.Eq(t, errors.Is(err, want), true)
}

func TestCountPendingIntegration(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://localhost/retry?sslmode=disable")
	check.NoErr(t, err)
	defer func() { _ = db.Close() }()

	n, err := retry.CountPending(db)
	check.NoErr(t, err)
	check.Eq(t, n >= 0, true)
}
