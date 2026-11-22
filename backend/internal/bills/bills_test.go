package bills

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/recurring"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/rules"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

var today = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

func pay(key, date string, cents int64) transactions.Transaction {
	return transactions.Transaction{MerchantKey: key, Name: key, Date: date, AmountCents: -cents, Flow: transfers.FlowSpending}
}

func month(s string) reports.Month {
	m, _ := reports.ParseMonth(s)
	return m
}

func TestBuild(t *testing.T) {
	txns := []transactions.Transaction{
		// Monthly, already paid this month.
		pay("netflix", "2026-09-05", 1599), pay("netflix", "2026-10-05", 1599), pay("netflix", "2026-11-05", 1599),
		// Monthly, due on the 25th.
		pay("rent", "2026-08-25", 150000), pay("rent", "2026-09-25", 150000), pay("rent", "2026-10-25", 150000),
		// Monthly, expected on the 15th and not paid yet: late.
		pay("phone", "2026-08-15", 5000), pay("phone", "2026-09-15", 5000), pay("phone", "2026-10-15", 5000),
		// Weekly, dismissed.
		pay("coffee", "2026-11-03", 500), pay("coffee", "2026-11-10", 500), pay("coffee", "2026-11-17", 500),
	}
	// A biweekly paycheck, paid on the 6th and 20th; next on Dec 4.
	for _, d := range []string{"2026-10-09", "2026-10-23", "2026-11-06", "2026-11-20"} {
		txns = append(txns, transactions.Transaction{MerchantKey: "acme", Name: "acme", Date: d, AmountCents: 200000, Flow: transfers.FlowIncome})
	}
	series := recurring.Payments(txns, today)
	paychecks := recurring.Detect(txns, transfers.FlowIncome, true, today)
	dismissed := []db.RecurringDismissal{{MerchantKey: "coffee", Name: "coffee", DismissedAt: "2026-11-20T00:00:00Z"}}

	s := build(month("2026-11"), today, series, paychecks, dismissed)
	if len(s.Bills) != 3 || s.Bills[0].Series.Key != "rent" || s.Bills[0].NextDate != "2026-11-25" {
		t.Fatalf("bills = %+v", s.Bills)
	}
	var cal []string
	for _, e := range s.Calendar {
		cal = append(cal, fmt.Sprintf("%s %s %s %d %s", e.Date, e.Kind, e.Name, e.AmountCents, e.Status))
	}
	// Paychecks are on the calendar but in no total.
	want := []string{
		"2026-11-05 bill netflix 1599 paid", "2026-11-06 paycheck acme 200000 paid", "2026-11-15 bill phone 5000 late",
		"2026-11-20 paycheck acme 200000 paid", "2026-11-25 bill rent 150000 due",
	}
	if fmt.Sprint(cal) != fmt.Sprint(want) {
		t.Errorf("calendar = %v, want %v", cal, want)
	}
	if s.PaidCents != 1599 || s.DueCents != 155000 || s.MonthlyCents != 156599 || s.YearlyCents != 156599*12 {
		t.Errorf("totals = paid %d due %d monthly %d yearly %d", s.PaidCents, s.DueCents, s.MonthlyCents, s.YearlyCents)
	}
	if len(s.Dismissed) != 1 || s.Dismissed[0].ID != ID("coffee") || s.Dismissed[0].Name != "coffee" {
		t.Errorf("dismissed = %+v", s.Dismissed)
	}

	// Next month: everything is still to come.
	s = build(month("2026-12"), today, series, nil, nil)
	if s.PaidCents != 0 || s.DueCents != 1599+150000+5000+5*500 || len(s.Calendar) != 8 {
		t.Errorf("december: paid %d due %d calendar %+v", s.PaidCents, s.DueCents, s.Calendar)
	}
	for _, e := range s.Calendar {
		if e.Status != StatusDue {
			t.Errorf("december entry %+v", e)
		}
	}
}

type fixture struct {
	t    *testing.T
	conn *sql.DB
	svc  *Service
	ctx  context.Context
	n    int
}

func newFixture(t *testing.T) *fixture {
	conn := dbtest.New(t)
	svc := NewService(conn, transactions.NewService(conn))
	svc.SetNow(func() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local) })
	return &fixture{t: t, conn: conn, svc: svc, ctx: context.Background()}
}

func (f *fixture) exec(query string, args ...any) sql.Result {
	f.t.Helper()
	res, err := f.conn.Exec(query, args...)
	if err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return res
}

func (f *fixture) pay(account int64, merchant, date string, cents int64) {
	f.t.Helper()
	f.n++
	ts := "2026-01-01T00:00:00Z"
	f.exec(`INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description, merchant_name,
		match_key, bank_category_id, created_at, updated_at)
		VALUES (?, 'plaid', ?, ?, ?, 'x', ?, ?, (SELECT id FROM categories WHERE name = 'Entertainment'), ?, ?)`,
		account, fmt.Sprintf("t%d", f.n), date, -cents, merchant, rules.MatchKey(&merchant, "x"), ts, ts)
}

func TestService(t *testing.T) {
	f := newFixture(t)
	ts := "2026-01-01T00:00:00Z"
	res := f.exec(`INSERT INTO accounts (name, type, created_at, updated_at) VALUES ('Checking', 'checking', ?, ?)`, ts, ts)
	acct, _ := res.LastInsertId()
	for _, d := range []string{"2026-09-05", "2026-10-05", "2026-11-05"} {
		f.pay(acct, "Netflix", d, 1599)
	}
	// Yearly, from almost two years back.
	f.pay(acct, "Costco", "2025-01-10", 6500)
	f.pay(acct, "Costco", "2026-01-10", 6500)

	s, err := f.svc.Summary(f.ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Month.String() != "2026-11" || len(s.Bills) != 2 || s.Bills[0].Series.Name != "Netflix" {
		t.Fatalf("summary = %+v", s)
	}
	if c := s.Bills[0].Series.Category; c == nil || c.Name != "Entertainment" {
		t.Errorf("category = %+v", c)
	}
	if s.Bills[1].Series.Cadence != recurring.Yearly || s.Bills[1].NextDate != "2027-01-10" {
		t.Errorf("yearly bill = %+v", s.Bills[1])
	}

	jan, err := f.svc.Summary(f.ctx, "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if jan.DueCents != 1599+6500 {
		t.Errorf("january due = %d", jan.DueCents)
	}
	for _, bad := range []string{"2026-10", "2027-12", "2026-13", "nov"} {
		var ve *ValidationError
		if _, err := f.svc.Summary(f.ctx, bad); !errors.As(err, &ve) {
			t.Errorf("month %q: err = %v", bad, err)
		}
	}

	netflix := s.Bills[0].ID
	if err := f.svc.Dismiss(f.ctx, netflix); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Dismiss(f.ctx, netflix); err != nil { // dismissing twice is fine
		t.Fatal(err)
	}
	s, _ = f.svc.Summary(f.ctx, "")
	if len(s.Bills) != 1 || len(s.Dismissed) != 1 || s.Dismissed[0].ID != netflix || s.Dismissed[0].Name != "Netflix" {
		t.Fatalf("after dismiss: bills %+v dismissed %+v", s.Bills, s.Dismissed)
	}
	if err := f.svc.Restore(f.ctx, netflix); err != nil {
		t.Fatal(err)
	}
	s, _ = f.svc.Summary(f.ctx, "")
	if len(s.Bills) != 2 || len(s.Dismissed) != 0 {
		t.Errorf("after restore: bills %+v dismissed %+v", s.Bills, s.Dismissed)
	}
	if err := f.svc.Restore(f.ctx, netflix); !errors.Is(err, ErrNotFound) {
		t.Errorf("second restore = %v", err)
	}
	if err := f.svc.Dismiss(f.ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("dismiss unknown = %v", err)
	}
}
