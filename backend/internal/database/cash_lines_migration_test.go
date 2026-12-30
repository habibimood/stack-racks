package database_test

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/migrations"
)

// Migration 22 rebuilds cash_entries; every existing entry must survive as a
// tag entry, and its tag must still delete it.
func TestCashLinesMigrationKeepsEntries(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, database.MemoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectSQLite3, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 21); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES (1, 'Trip', 't', 't')`,
		`INSERT INTO cash_entries (id, tag_id, date, amount_cents, description, notes, created_at, updated_at)
		 VALUES (7, 1, '2026-11-04', 1250, 'Taxi', 'to airport', 'c', 'u')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var tag, amount int64
	var withdrawal, category any
	var desc, notes, created string
	if err := db.QueryRowContext(ctx, `SELECT tag_id, withdrawal_id, category_id, amount_cents, description, notes, created_at FROM cash_entries WHERE id = 7`).
		Scan(&tag, &withdrawal, &category, &amount, &desc, &notes, &created); err != nil {
		t.Fatal(err)
	}
	if tag != 1 || withdrawal != nil || category != nil || amount != 1250 || desc != "Taxi" || notes != "to airport" || created != "c" {
		t.Errorf("entry: %d %v %v %d %q %q %q", tag, withdrawal, category, amount, desc, notes, created)
	}
	// An entry belongs to a tag or a withdrawal, not both or neither.
	if _, err := db.ExecContext(ctx, `INSERT INTO cash_entries (date, amount_cents, description, created_at, updated_at) VALUES ('2026-11-04', 1, 'x', 't', 't')`); err == nil {
		t.Error("an entry with neither a tag nor a withdrawal was accepted")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM tags WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM cash_entries`).Scan(&n); err != nil || n != 0 {
		t.Errorf("after deleting the tag: %d entries, %v", n, err)
	}
}
