package database_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/migrations"
)

func TestMigrateFreshFileDatabaseIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("second migrate should be a no-op: %v", err)
	}

	for _, table := range []string{"user_credentials", "sessions", "accounts", "plaid_items", "categories", "transactions"} {
		var name string
		err := db.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&name)
		if err != nil {
			t.Errorf("table %s missing: %v", table, err)
		}
	}
	// PFC v2 primaries are seeded once, not again on the no-op second migrate.
	var cats int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM categories WHERE plaid_primary IS NOT NULL").Scan(&cats); err != nil || cats != 18 {
		t.Errorf("seeded categories = %d (err %v), want 18", cats, err)
	}

	var fk int
	if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d (err %v), want 1", fk, err)
	}
	var mode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q (err %v), want wal", mode, err)
	}
}

// Migration 3 (Plaid) must apply cleanly to a database that already holds
// accounts created under migrations 1-2, leaving existing rows intact.
func TestPlaidMigrationOnExistingData(t *testing.T) {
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
	if _, err := p.UpTo(ctx, 2); err != nil {
		t.Fatalf("migrate to 2: %v", err)
	}
	const ts = "2026-01-01T00:00:00Z"
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (name, type, opening_balance_cents, opening_balance_date, created_at, updated_at)
		VALUES ('Manual Visa', 'credit_card', -12345, '2026-01-01', ?, ?)`, ts, ts); err != nil {
		t.Fatal(err)
	}

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}
	var name string
	var cents int64
	var linked, balance any
	err = db.QueryRowContext(ctx, `SELECT name, opening_balance_cents, plaid_item_id, current_balance_cents FROM accounts`).Scan(&name, &cents, &linked, &balance)
	if err != nil || name != "Manual Visa" || cents != -12345 || linked != nil || balance != nil {
		t.Fatalf("existing row after migration: %q %d %v %v (err %v)", name, cents, linked, balance, err)
	}
}

func TestSchemaRejectsBadMoneyAndTypes(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, database.MemoryPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	const ts = "2026-01-01T00:00:00Z"
	// A real account so transaction rows fail on the constraint under test,
	// not on the foreign key.
	if _, err := db.ExecContext(ctx, "INSERT INTO accounts (id, name, type, created_at, updated_at) VALUES (1, 'a', 'cash', ?, ?)", ts, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description, created_at, updated_at) VALUES (1, 'plaid', 'ok', '2026-01-01', -150, 'd', ?, ?)", ts, ts); err != nil {
		t.Fatalf("valid transaction rejected: %v", err)
	}
	tests := []struct {
		name  string
		query string
		args  []any
	}{
		{"float cents rejected by STRICT", "INSERT INTO accounts (name, type, opening_balance_cents, opening_balance_date, created_at, updated_at) VALUES ('a', 'checking', 10.5, '2026-01-01', ?, ?)", []any{ts, ts}},
		{"unknown type", "INSERT INTO accounts (name, type, created_at, updated_at) VALUES ('a', 'crypto', ?, ?)", []any{ts, ts}},
		{"blank name", "INSERT INTO accounts (name, type, created_at, updated_at) VALUES ('   ', 'checking', ?, ?)", []any{ts, ts}},
		{"balance without date", "INSERT INTO accounts (name, type, opening_balance_cents, created_at, updated_at) VALUES ('a', 'checking', 100, ?, ?)", []any{ts, ts}},
		{"float transaction amount", "INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description, created_at, updated_at) VALUES (1, 'plaid', 'x', '2026-01-01', 1.5, 'd', ?, ?)", []any{ts, ts}},
		{"unknown transaction source", "INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description, created_at, updated_at) VALUES (1, 'ofx', 'x', '2026-01-01', 1, 'd', ?, ?)", []any{ts, ts}},
		{"second credentials row", "INSERT INTO user_credentials (id, password_hash, updated_at) VALUES (2, 'x', ?)", []any{ts}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, tt.query, tt.args...); err == nil {
				t.Fatal("expected constraint error, got nil")
			}
		})
	}
}

func TestTimestampRoundTripIsUTCAndSortable(t *testing.T) {
	loc := time.FixedZone("UTC-5", -5*60*60)
	in := time.Date(2026, 3, 1, 19, 30, 15, 999, loc)

	s := database.FormatTimestamp(in)
	if s != "2026-03-02T00:30:15Z" {
		t.Fatalf("FormatTimestamp = %q", s)
	}
	out, err := database.ParseTimestamp(s)
	if err != nil {
		t.Fatalf("ParseTimestamp: %v", err)
	}
	if !out.Equal(in.Truncate(time.Second)) {
		t.Fatalf("round trip = %v, want %v", out, in)
	}

	earlier := database.FormatTimestamp(in.Add(-time.Hour))
	if !(earlier < s) {
		t.Fatalf("expected %q < %q lexicographically", earlier, s)
	}
}

func TestCategoryColorMigrationOnExistingData(t *testing.T) {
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
	if _, err := p.UpTo(ctx, 8); err != nil {
		t.Fatalf("migrate to 8: %v", err)
	}
	const ts = "2026-01-01T00:00:00Z"
	if _, err := db.ExecContext(ctx, `INSERT INTO categories (name, kind, custom, created_at)
		VALUES ('Coffee', 'expense', 1, ?), ('Kids', 'expense', 1, ?)`, ts, ts); err != nil {
		t.Fatal(err)
	}

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}
	want := map[string]string{
		"Coffee": "#f43f5e", "Kids": "#0369a1", // custom palette in creation order
		"Food & Drink": "#f59e0b", "Income": "#22c55e", "Credit Card Payment": "#71717a",
	}
	for name, color := range want {
		var got string
		if err := db.QueryRowContext(ctx, `SELECT color FROM categories WHERE name = ?`, name).Scan(&got); err != nil || got != color {
			t.Errorf("%s: color %q (err %v), want %s", name, got, err, color)
		}
	}
	var view string
	if err := db.QueryRowContext(ctx, `SELECT report_view FROM settings`).Scan(&view); err != nil || view != "pie" {
		t.Errorf("settings row: %q (err %v)", view, err)
	}
	// The schema rejects malformed colors and a second settings row.
	for _, q := range []string{
		`UPDATE categories SET color = '#FFFFFF' WHERE name = 'Kids'`,
		`UPDATE categories SET color = 'red' WHERE name = 'Kids'`,
		`INSERT INTO settings (id, updated_at) VALUES (2, '` + ts + `')`,
		`UPDATE settings SET report_view = 'bar'`,
	} {
		if _, err := db.ExecContext(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}
