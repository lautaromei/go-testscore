package capdb

import (
	"database/sql"
	"testing"
)

// openDB reaches the database/sql.Open root directly.
func openDB() (*sql.DB, error) { // want openDB:"^caps=DB$"
	return sql.Open("driver", "dsn")
}

// TestQuery reaches CapDB transitively through the local helper.
func TestQuery(t *testing.T) { // want TestQuery:"^caps=DB$"
	db, err := openDB()
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = db
}
