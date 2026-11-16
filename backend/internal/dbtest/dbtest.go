// Package dbtest provides a real, migrated in-memory SQLite database for tests.
package dbtest

import (
	"context"
	"database/sql"
	"testing"

	"personalfinance/backend/internal/database"
)

// New returns a fresh in-memory database with all migrations applied.
// It is closed automatically when the test finishes.
func New(tb testing.TB) *sql.DB {
	tb.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, database.MemoryPath)
	if err != nil {
		tb.Fatalf("open test database: %v", err)
	}
	tb.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		tb.Fatalf("migrate test database: %v", err)
	}
	return db
}
