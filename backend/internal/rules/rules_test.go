package rules

import (
	"context"
	"database/sql"
	"testing"

	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/dbtest"
)

func ptr(s string) *string { return &s }

// Descriptions below are invented, in the style of each bank's exports.
func TestMatchKey(t *testing.T) {
	tests := []struct {
		name        string
		merchant    *string
		description string
		want        string
	}{
		{"merchant name wins", ptr("Starbucks"), "STARBUCKS STORE 01234 SEATTLE WA", "m:starbucks"},
		{"merchant punctuation and case", ptr("  Trader Joe's "), "x", "m:trader joe s"},
		{"merchant keeps digits", ptr("7-Eleven"), "x", "m:7 eleven"},
		{"blank merchant falls back", ptr("  "), "NETFLIX.COM", "d:netflix com"},

		// Bank of America checking: no merchant, noisy descriptions.
		{"bofa zelle conf code", nil, "Zelle payment to Jane Roe Conf# h7k2mq", "d:zelle payment to jane roe conf"},
		{"bofa zelle other conf", nil, "Zelle payment to Jane Roe Conf# ZZQPX", "d:zelle payment to jane roe conf"},
		{"bofa zelle other person", nil, "Zelle payment to John Moe Conf# h7k2mq", "d:zelle payment to john moe conf"},
		{"bofa ach ids", nil, "PAYROLL CO DES:PAYROLL ID:XXXXX12 INDN:ROE JANE CO ID:ABCDEFG PPD", "d:payroll co des payroll id indn roe jane co id ppd"},
		{"bofa ach only ids differ", nil, "PAYROLL CO DES:PAYROLL ID:QQQQ INDN:ROE JANE CO ID:HIJKLMN PPD", "d:payroll co des payroll id indn roe jane co id ppd"},
		{"bofa card purchase", nil, "CHECKCARD 1114 SHELL OIL 57444 HOUSTON TX 24431064318", "d:checkcard shell oil houston tx"},

		// Card-style descriptions when Plaid has no merchant.
		{"amex", nil, "AMAZON MARKETPLACE NA PA AMZN.COM/BILL WA", "d:amazon marketplace na pa amzn com bill wa"},
		{"chase store number", nil, "TST* BLUE BOTTLE #12 OAKLAND CA", "d:tst blue bottle oakland ca"},

		{"word id is not a reference", nil, "IDAHO POWER BILL", "d:idaho power bill"},
		{"only digits and noise", nil, "#1234 05/11 99.12", ""},
		{"empty", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchKey(tt.merchant, tt.description); got != tt.want {
				t.Errorf("MatchKey = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMerchantAndDescriptionKeysDoNotCollide(t *testing.T) {
	if MatchKey(ptr("Netflix"), "x") == MatchKey(nil, "Netflix") {
		t.Fatal("merchant and description keys collide")
	}
}

func TestLabel(t *testing.T) {
	if got := Label(ptr(" Starbucks "), "STARBUCKS 123"); got != "Starbucks" {
		t.Errorf("Label with merchant = %q", got)
	}
	if got := Label(nil, "  Zelle   payment to  Jane "); got != "Zelle payment to Jane" {
		t.Errorf("Label without merchant = %q", got)
	}
}

func TestApply(t *testing.T) {
	ctx := context.Background()
	conn := dbtest.New(t)
	q := db.New(conn)
	const ts = "2026-11-20T00:00:00Z"
	exec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := conn.Exec(query, args...)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	acct := exec(`INSERT INTO accounts (name, type, created_at, updated_at) VALUES ('c', 'checking', ?, ?)`, ts, ts)
	var food, travel int64
	conn.QueryRow(`SELECT id FROM categories WHERE name = 'Food & Drink'`).Scan(&food)
	conn.QueryRow(`SELECT id FROM categories WHERE name = 'Travel'`).Scan(&travel)

	// Rows written before match keys existed: match_key is NULL.
	txn := func(ext, merchant, desc string) int64 {
		var m any
		if merchant != "" {
			m = merchant
		}
		return exec(`INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description,
			merchant_name, bank_category_id, created_at, updated_at) VALUES (?, 'plaid', ?, '2026-11-01', -500, ?, ?, ?, ?, ?)`,
			acct, ext, desc, m, food, ts, ts)
	}
	coffee1 := txn("a", "Starbucks", "STARBUCKS 1")
	coffee2 := txn("b", "STARBUCKS", "STARBUCKS 2")
	other := txn("c", "", "SOMETHING ELSE")

	ruleCat := func(id int64) sql.NullInt64 {
		t.Helper()
		var v sql.NullInt64
		if err := conn.QueryRow(`SELECT rule_category_id FROM transactions WHERE id = ?`, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Backfills keys even with no rules.
	if err := Apply(ctx, q, ts); err != nil {
		t.Fatal(err)
	}
	var key string
	conn.QueryRow(`SELECT match_key FROM transactions WHERE id = ?`, other).Scan(&key)
	if key != "d:something else" {
		t.Fatalf("backfilled key = %q", key)
	}

	exec(`INSERT INTO category_rules (match_key, label, category_id, created_at, updated_at) VALUES ('m:starbucks', 'Starbucks', ?, ?, ?)`, travel, ts, ts)
	if err := Apply(ctx, q, ts); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{coffee1, coffee2} {
		if got := ruleCat(id); !got.Valid || got.Int64 != travel {
			t.Errorf("txn %d rule category = %v, want %d", id, got, travel)
		}
	}
	if got := ruleCat(other); got.Valid {
		t.Errorf("unmatched txn got rule category %v", got)
	}

	exec(`DELETE FROM category_rules`)
	if err := Apply(ctx, q, ts); err != nil {
		t.Fatal(err)
	}
	if got := ruleCat(coffee1); got.Valid {
		t.Errorf("rule category not cleared after rule deleted: %v", got)
	}
}
