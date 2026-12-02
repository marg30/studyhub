// Package testdb gives each test its own PostgreSQL schema.
package testdb

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"

	_ "studyhub/internal/pq"
)

// DSN returns a keyword/value connection string pointing at a fresh schema.
func DSN(t *testing.T) string {
	t.Helper()
	base := os.Getenv("STUDYHUB_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("set STUDYHUB_TEST_DATABASE_URL (keyword=value form) to run database tests")
	}
	db, err := sql.Open("libpq", base)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("test_%d", rand.Uint64())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return base + " options='-c search_path=" + schema + "'"
}
