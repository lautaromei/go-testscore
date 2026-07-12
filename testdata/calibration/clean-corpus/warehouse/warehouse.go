// Package warehouse tracks stock levels with a pure reservation function plus a
// database-backed row count, giving the corpus a second medium integration test.
package warehouse

import "database/sql"

// Reserve subtracts want from have, reporting whether it fit.
func Reserve(have, want int) (int, bool) {
	if want > have {
		return have, false
	}
	return have - want, true
}

// TotalRows returns the number of stock rows.
func TotalRows(db *sql.DB) (int, error) {
	var n int
	if err := db.QueryRow("SELECT count(*) FROM stock").Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
