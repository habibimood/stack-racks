package goals

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
)

func month(t *testing.T, s string) reports.Month {
	t.Helper()
	m, err := reports.ParseMonth(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func goal(id int64, target int64, targetMonth string, completed bool) db.SavingsGoal {
	g := db.SavingsGoal{ID: id, Name: "G", TargetCents: target, Priority: id}
	if targetMonth != "" {
		g.TargetMonth = sql.NullString{String: targetMonth, Valid: true}
	}
	if completed {
		g.CompletedAt = sql.NullString{String: "2026-01-01T00:00:00Z", Valid: true}
	}
	return g
}

func account(balance int64) []db.ListSavingsAccountsRow {
	return []db.ListSavingsAccountsRow{{ID: 1, Name: "Savings", CurrentBalanceCents: sql.NullInt64{Int64: balance, Valid: true}}}
}

func txn(date string, cents int64, detailed string) transactions.Transaction {
	t := transactions.Transaction{AccountID: 1, Date: date, AmountCents: cents}
	if detailed != "" {
		t.PlaidCategoryDetailed = &detailed
	}
	return t
}

func TestFlows(t *testing.T) {
	removed := time.Now()
	txns := []transactions.Transaction{
		txn("2025-11-30", 99900, ""), // before the 12 months
		txn("2026-08-05", 50000, ""),
		txn("2026-09-05", 50000, "TRANSFER_IN_FROM_APPS"),
		txn("2026-10-05", 50000, ""),
		txn("2026-11-02", 40000, ""),
		txn("2026-11-10", -30000, ""),
		txn("2026-11-30", 125, "INCOME_INTEREST_EARNED"),
		{AccountID: 1, Date: "2026-11-11", AmountCents: -70000, RemovedAt: &removed},
	}
	h := flows(month(t, "2026-11"), txns)
	if len(h) != HistoryMonths || h[0].Month.String() != "2025-12" || h[11].Month.String() != "2026-11" {
		t.Fatalf("months = %s..%s (%d)", h[0].Month, h[len(h)-1].Month, len(h))
	}
	nov := h[11]
	if nov.DepositsCents != 40000 || nov.WithdrawalsCents != 30000 || nov.InterestCents != 125 || nov.ContributedCents != 10000 {
		t.Errorf("november = %+v", nov)
	}
	if h[10].ContributedCents != 50000 || h[0].ContributedCents != 0 {
		t.Errorf("october %d, december %d", h[10].ContributedCents, h[0].ContributedCents)
	}
}

func TestBuild(t *testing.T) {
	nov := month(t, "2026-11")
	rows := []db.SavingsGoal{
		goal(1, 300000, "", true),         // completed: keeps its $3,000 first
		goal(2, 500000, "2027-04", false), // $5,000 by April
		goal(3, 200000, "", false),
	}
	txns := []transactions.Transaction{
		txn("2026-08-05", 60000, ""),
		txn("2026-09-05", 60000, ""),
		txn("2026-10-05", 60000, ""),
		txn("2026-11-03", 100000, ""),
		txn("2026-11-20", 500, "INCOME_INTEREST_EARNED"),
	}
	// $6,000 now; $4,995 at the start of November.
	s := build(nov, rows, account(600000), txns)

	if s.BalanceCents != 600000 || s.AverageContributionCents != 60000 {
		t.Fatalf("balance %d, average %d", s.BalanceCents, s.AverageContributionCents)
	}
	if len(s.Completed) != 1 || s.Completed[0].SavedCents != 300000 {
		t.Fatalf("completed = %+v", s.Completed)
	}
	g2, g3 := s.Open[0], s.Open[1]
	if g2.SavedCents != 300000 || g2.RemainingCents != 200000 || g3.SavedCents != 0 || g3.RemainingCents != 200000 {
		t.Errorf("open = %+v / %+v", g2, g3)
	}
	// From the start of November: $5,000 - $1,995 = $3,005 over 6 months.
	if g2.MonthlyNeededCents == nil || *g2.MonthlyNeededCents != 50084 || s.NeededThisMonthCents != 50084 {
		t.Errorf("needed = %v, total %d", g2.MonthlyNeededCents, s.NeededThisMonthCents)
	}
	if g3.MonthlyNeededCents != nil || g3.OnTrack != nil {
		t.Errorf("undated goal got a need or a pace verdict: %+v", g3)
	}
	// $600 a month: goal 2 in 4 months (March), goal 3 after 7 (June).
	if g2.ProjectedMonth == nil || *g2.ProjectedMonth != "2027-03" || g2.OnTrack == nil || !*g2.OnTrack {
		t.Errorf("goal 2 pace = %v %v", g2.ProjectedMonth, g2.OnTrack)
	}
	if g3.ProjectedMonth == nil || *g3.ProjectedMonth != "2027-06" {
		t.Errorf("goal 3 projected = %v", g3.ProjectedMonth)
	}

	// Withdrawals take from the lowest priority first, and with nothing saved
	// on average there is no projection, so a dated goal is off track.
	s = build(nov, rows, account(350000), []transactions.Transaction{txn("2026-11-03", -250000, "")})
	if s.Completed[0].SavedCents != 300000 || s.Open[0].SavedCents != 50000 || s.Open[1].SavedCents != 0 {
		t.Errorf("after withdrawal: %d / %d / %d", s.Completed[0].SavedCents, s.Open[0].SavedCents, s.Open[1].SavedCents)
	}
	if s.ThisMonth.WithdrawalsCents != 250000 || s.ThisMonth.ContributedCents != -250000 {
		t.Errorf("this month = %+v", s.ThisMonth)
	}
	if s.Open[0].ProjectedMonth != nil || s.Open[0].OnTrack == nil || *s.Open[0].OnTrack {
		t.Errorf("no pace: %v %v", s.Open[0].ProjectedMonth, s.Open[0].OnTrack)
	}

	// A completed goal comes up short when the balance drops below it.
	s = build(nov, rows, account(100000), nil)
	if s.Completed[0].SavedCents != 100000 || s.Completed[0].RemainingCents != 200000 {
		t.Errorf("short completed goal = %+v", s.Completed[0])
	}
}

func TestBuildPastDueAndNoAccount(t *testing.T) {
	nov := month(t, "2026-11")
	s := build(nov, []db.SavingsGoal{goal(1, 100000, "2026-09", false)}, nil, nil)
	if s.BalanceCents != 0 || len(s.Accounts) != 0 {
		t.Errorf("no account: %+v", s)
	}
	// Past its month: everything is needed now.
	if n := s.Open[0].MonthlyNeededCents; n == nil || *n != 100000 {
		t.Errorf("past due need = %v", n)
	}
}

type fixture struct {
	t    *testing.T
	conn *sql.DB
	svc  *Service
	ctx  context.Context
}

func newFixture(t *testing.T) *fixture {
	conn := dbtest.New(t)
	svc := NewService(conn, transactions.NewService(conn))
	svc.SetNow(func() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local) })
	return &fixture{t: t, conn: conn, svc: svc, ctx: context.Background()}
}

func (f *fixture) savings(balance int64) {
	f.t.Helper()
	ts := "2026-01-01T00:00:00Z"
	_, err := f.conn.Exec(`INSERT INTO accounts (name, type, current_balance_cents, created_at, updated_at)
		VALUES ('Savings', 'savings', ?, ?, ?)`, balance, ts, ts)
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) setBalance(balance int64) {
	f.t.Helper()
	if _, err := f.conn.Exec(`UPDATE accounts SET current_balance_cents = ? WHERE type = 'savings'`, balance); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) create(name string, target int64, targetMonth *string) int64 {
	f.t.Helper()
	id, err := f.svc.Create(f.ctx, Input{Name: name, TargetCents: target, TargetMonth: targetMonth})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) summary() Summary {
	f.t.Helper()
	s, err := f.svc.Summary(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

func TestServiceCompletesFundedGoals(t *testing.T) {
	f := newFixture(t)
	f.savings(150000)
	emergency := f.create("Emergency fund", 100000, nil)
	trip := f.create("  Trip  ", 100000, nil)

	s := f.summary()
	if len(s.Completed) != 1 || s.Completed[0].ID != emergency || s.Completed[0].CompletedAt == nil {
		t.Fatalf("completed = %+v", s.Completed)
	}
	if len(s.Open) != 1 || s.Open[0].ID != trip || s.Open[0].Name != "Trip" || s.Open[0].SavedCents != 50000 {
		t.Fatalf("open = %+v", s.Open)
	}

	// The money stays set aside: a later drop leaves the completed goal whole
	// and it doesn't reopen.
	f.setBalance(120000)
	s = f.summary()
	if len(s.Completed) != 1 || s.Completed[0].SavedCents != 100000 || s.Open[0].SavedCents != 20000 {
		t.Errorf("after drop: completed %+v open %+v", s.Completed, s.Open)
	}
	if err := f.svc.Update(f.ctx, emergency, Input{Name: "X", TargetCents: 1}); err == nil {
		t.Error("changed a completed goal")
	}

	// Deleting it frees its money for the trip, which then completes too.
	if err := f.svc.Delete(f.ctx, emergency); err != nil {
		t.Fatal(err)
	}
	s = f.summary()
	if len(s.Open) != 0 || len(s.Completed) != 1 || s.Completed[0].ID != trip {
		t.Errorf("after delete: open %+v completed %+v", s.Open, s.Completed)
	}
	if err := f.svc.Delete(f.ctx, emergency); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete = %v", err)
	}
}

func TestServiceReorderAndValidate(t *testing.T) {
	f := newFixture(t)
	f.savings(50000)
	a := f.create("A", 100000, nil)
	b := f.create("B", 100000, nil)

	if err := f.svc.Reorder(f.ctx, []int64{b, a}); err != nil {
		t.Fatal(err)
	}
	s := f.summary()
	if s.Open[0].ID != b || s.Open[0].SavedCents != 50000 || s.Open[1].SavedCents != 0 {
		t.Errorf("after reorder: %+v", s.Open)
	}
	for _, ids := range [][]int64{{a}, {a, a}, {a, b, 99}} {
		var ve *ValidationError
		if err := f.svc.Reorder(f.ctx, ids); !errors.As(err, &ve) {
			t.Errorf("reorder %v = %v", ids, err)
		}
	}

	past, bad, ok := "2026-10", "2026-13", "2027-06"
	for _, in := range []Input{
		{Name: " ", TargetCents: 100},
		{Name: "X", TargetCents: 0},
		{Name: "X", TargetCents: MaxTargetCents + 1},
		{Name: "X", TargetCents: 100, TargetMonth: &past},
		{Name: "X", TargetCents: 100, TargetMonth: &bad},
	} {
		var ve *ValidationError
		if _, err := f.svc.Create(f.ctx, in); !errors.As(err, &ve) {
			t.Errorf("create %+v = %v", in, err)
		}
	}
	if err := f.svc.Update(f.ctx, a, Input{Name: "A2", TargetCents: 200000, TargetMonth: &ok}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Update(f.ctx, 999, Input{Name: "A2", TargetCents: 1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update missing = %v", err)
	}
}
