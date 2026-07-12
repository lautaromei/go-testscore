// Package retry offers a pure retry combinator plus a database-backed counter,
// giving the corpus one medium (database) integration test.
package retry

import "database/sql"

// Do runs fn up to max times, returning the last error.
func Do(max int, fn func() error) error {
	var err error
	for i := 0; i < max; i++ {
		if err = fn(); err == nil {
			return nil
		}
	}
	return err
}

// CountPending returns the number of pending rows.
func CountPending(db *sql.DB) (int, error) {
	var n int
	if err := db.QueryRow("SELECT count(*) FROM jobs WHERE pending").Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
