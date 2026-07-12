package warehouse_test

// Two small/narrow unit tests plus one medium integration test opening a
// database handle (database/sql -> medium size).

import (
	"database/sql"
	"testing"

	"example.com/cleancorpus/check"
	"example.com/cleancorpus/warehouse"
)

func TestReserveFits(t *testing.T) {
	left, ok := warehouse.Reserve(10, 3)

	check.Eq(t, ok, true)
	check.Eq(t, left, 7)
}

func TestReserveRejectsOverdraw(t *testing.T) {
	left, ok := warehouse.Reserve(2, 5)

	check.Eq(t, ok, false)
	check.Eq(t, left, 2)
}

func TestTotalRowsIntegration(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://localhost/warehouse?sslmode=disable")
	check.NoErr(t, err)
	defer func() { _ = db.Close() }()

	n, err := warehouse.TotalRows(db)
	check.NoErr(t, err)
	check.Eq(t, n >= 0, true)
}
