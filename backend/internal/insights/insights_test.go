package insights

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

var (
	food    = &transactions.Category{ID: 1, Name: "Food", Kind: transfers.KindExpense}
	rent    = &transactions.Category{ID: 2, Name: "Rent", Kind: transfers.KindExpense}
	fun     = &transactions.Category{ID: 3, Name: "Fun", Kind: transfers.KindExpense}
	travel  = &transactions.Category{ID: 4, Name: "Travel", Kind: transfers.KindExpense}
	gas     = &transactions.Category{ID: 5, Name: "Gas", Kind: transfers.KindExpense}
	gifts   = &transactions.Category{ID: 6, Name: "Gifts", Kind: transfers.KindExpense}
	payroll = &transactions.Category{ID: 9, Name: "Income", Kind: transfers.KindIncome}
)

func spend(date string, c *transactions.Category, cents int64) transactions.Transaction {
	return transactions.Transaction{Date: date, Category: c, AmountCents: -cents, Flow: transfers.FlowSpending}
}

func earn(date string, cents int64) transactions.Transaction {
	return transactions.Transaction{Date: date, Category: payroll, AmountCents: cents, Flow: transfers.FlowIncome}
}

func month(s string) reports.Month {
	m, _ := reports.ParseMonth(s)
	return m
}

func pct(p *int64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprint(*p)
}

func TestTopCategoriesPastMonth(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.Local)
	all := []transactions.Transaction{
		spend("2026-09-03", food, 99999), // two months back: ignored
		spend("2026-10-02", food, 40000), spend("2026-10-30", rent, 150000), spend("2026-10-10", fun, 5000),
		spend("2026-11-01", food, 30000), spend("2026-11-28", food, 20000), // after today, but a past month counts in full
	}
	// October is a full month: compared with all of September.
	got := summarize(month("2026-10"), now, all[:4])
	if got.ThroughDay != 0 || len(got.TopCategories) != 3 {
		t.Fatalf("october = %+v", got)
	}
	f := got.TopCategories[1]
	if f.Category != food || f.AmountCents != 40000 || f.PreviousCents != 99999 || f.ChangeCents != -59999 || pct(f.ChangePercent) != "-60" {
		t.Errorf("food = %+v %s", f, pct(f.ChangePercent))
	}
	if r := got.TopCategories[0]; r.Category != rent || r.ChangePercent != nil || r.ChangeCents != 150000 {
		t.Errorf("rent (new) = %+v", r)
	}
}

func TestTopCategoriesCurrentMonthComparesSameDays(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.Local)
	all := []transactions.Transaction{
		spend("2026-10-05", food, 10000), spend("2026-10-22", food, 5000), spend("2026-10-23", food, 70000), // the 23rd is after "today"
		spend("2026-11-04", food, 30000),
		spend("2026-11-06", fun, 1000), spend("2026-11-07", fun, -1500), // refunded: nets negative, left out
		spend("2026-11-08", rent, 100), spend("2026-11-08", travel, 200), spend("2026-11-08", gas, 300),
		spend("2026-11-08", gifts, 400), spend("2026-11-08", nil, 50),
	}
	got := summarize(month("2026-11"), now, all)
	if got.ThroughDay != 22 {
		t.Errorf("through day = %d", got.ThroughDay)
	}
	var names []string
	for _, c := range got.TopCategories {
		name := "none"
		if c.Category != nil {
			name = c.Category.Name
		}
		names = append(names, name)
	}
	if fmt.Sprint(names) != "[Food Gifts Gas Travel Rent]" {
		t.Errorf("top = %v", names)
	}
	f := got.TopCategories[0]
	if f.PreviousCents != 15000 || pct(f.ChangePercent) != "100" {
		t.Errorf("food = %+v %s", f, pct(f.ChangePercent))
	}
}

func TestSameDaysCapsAtShortMonth(t *testing.T) {
	now := time.Date(2027, 3, 31, 12, 0, 0, 0, time.Local)
	all := []transactions.Transaction{spend("2027-02-28", food, 1000), spend("2027-03-30", food, 2000)}
	got := summarize(month("2027-03"), now, all)
	if f := got.TopCategories[0]; f.PreviousCents != 1000 || got.ThroughDay != 31 {
		t.Errorf("march = %+v through %d", f, got.ThroughDay)
	}
}

func TestSavings(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.Local)
	all := []transactions.Transaction{
		{Date: "2024-12-01", AmountCents: 50000, Flow: transfers.FlowTransferInternal}, // not counted, not "since"
		earn("2025-06-01", 100000), spend("2025-06-02", food, 20000),
		earn("2026-01-15", 300000), spend("2026-01-20", rent, 150000),
		// October: spending, no income.
		spend("2026-10-01", food, 10000),
		// November, with a refund and money from a person (not income).
		earn("2026-11-01", 400000), spend("2026-11-02", rent, 100000), spend("2026-11-03", food, -5000),
		{Date: "2026-11-04", AmountCents: 70000, Flow: transfers.FlowTransferExternal},
	}
	s := summarize(month("2026-11"), now, all).Savings
	if s.Month.IncomeCents != 400000 || s.Month.SpendingCents != 95000 || s.Month.SavedCents != 305000 || pct(s.Month.RateBP) != "7625" {
		t.Errorf("month = %+v %s", s.Month, pct(s.Month.RateBP))
	}
	if len(s.Trend) != 12 || s.Trend[0].Month.String() != "2025-12" || s.Trend[11].Month.String() != "2026-11" {
		t.Fatalf("trend = %+v", s.Trend)
	}
	if oct := s.Trend[10]; oct.RateBP != nil || oct.SavedCents != -10000 {
		t.Errorf("october = %+v", oct)
	}
	// YTD: 700000 in, 255000 out -> 445000 saved, 63.57%.
	if y := s.YearToDate; y.SavedCents != 445000 || pct(y.RateBP) != "6357" {
		t.Errorf("ytd = %+v %s", y, pct(y.RateBP))
	}
	// All time adds June 2025: 800000 in, 275000 out.
	if a := s.AllTime; a.SavedCents != 525000 || pct(a.RateBP) != "6563" || s.Since != "2025-06-01" {
		t.Errorf("all time = %+v %s since %s", a, pct(a.RateBP), s.Since)
	}
	// Negative rates round away from zero too.
	if p := point([]transactions.Transaction{earn("2026-01-01", 30000), spend("2026-01-02", food, 40001)}); pct(p.RateBP) != "-3334" {
		t.Errorf("negative rate = %s", pct(p.RateBP))
	}
}

func cb(c *transactions.Category, budget *int64, spent int64) budgets.CategoryBudget {
	return budgets.CategoryBudget{Category: *c, BudgetedCents: budget, SpentCents: spent}
}

func ptr(v int64) *int64 { return &v }

func TestOverspending(t *testing.T) {
	mb := func(m string, cats ...budgets.CategoryBudget) budgets.MonthBudget {
		return budgets.MonthBudget{Month: month(m), Categories: cats}
	}
	// Newest first.
	months := []budgets.MonthBudget{
		mb("2026-10", cb(food, ptr(30000), 35000), cb(fun, ptr(5000), 6000), cb(rent, ptr(0), 100), cb(gas, nil, 9999), cb(travel, ptr(1000), 1000)),
		mb("2026-09", cb(food, ptr(30000), 31000), cb(fun, ptr(5000), 9000), cb(rent, ptr(0), 50), cb(gas, nil, 9999), cb(travel, ptr(1000), 5000)),
		// Food's budget was lower in August: it was over then, by the budget of the time.
		mb("2026-08", cb(food, ptr(20000), 25000), cb(fun, ptr(5000), 4000), cb(rent, ptr(0), 10), cb(travel, ptr(1000), 5000)),
		mb("2026-07", cb(food, ptr(20000), 20001), cb(rent, nil, 10), cb(travel, ptr(1000), 5000)),
		mb("2026-06", cb(food, ptr(20000), 1)),
	}
	got := overspending(months)
	var rows []string
	for _, o := range got {
		rows = append(rows, fmt.Sprintf("%s %d since %s over %d avg %d budget %d spent %d",
			o.Category.Name, o.StreakMonths, o.Since, o.OverCents, o.AverageOverCents, o.BudgetedCents, o.SpentCents))
	}
	// Fun broke its streak in August; Travel met its budget exactly in October; Gas has no budget.
	want := []string{
		"Food 4 since 2026-07 over 11001 avg 2750 budget 30000 spent 35000",
		"Rent 3 since 2026-08 over 160 avg 53 budget 0 spent 100",
	}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Errorf("overspending =\n%v\nwant\n%v", rows, want)
	}
	if len(overspending(nil)) != 0 || overspending(nil) == nil {
		t.Error("empty overspending should be an empty list")
	}
}

func TestService(t *testing.T) {
	ctx := context.Background()
	conn := dbtest.New(t)
	txns := transactions.NewService(conn)
	bud := budgets.NewService(conn, txns, reports.NewService(conn, txns))
	svc := NewService(txns, bud)
	clock := func() time.Time { return time.Date(2026, 11, 22, 12, 0, 0, 0, time.Local) }
	svc.SetNow(clock)
	bud.SetNow(clock)

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	ts := "2026-01-01T00:00:00Z"
	exec(`INSERT INTO accounts (id, name, type, created_at, updated_at) VALUES (1, 'Checking', 'checking', ?, ?)`, ts, ts)
	n := 0
	add := func(date string, cents int64, category string) {
		t.Helper()
		n++
		exec(`INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description, merchant_name,
			bank_category_id, created_at, updated_at)
			VALUES (1, 'plaid', ?, ?, ?, 'x', 'Shop', (SELECT id FROM categories WHERE name = ?), ?, ?)`,
			fmt.Sprintf("t%d", n), date, cents, category, ts, ts)
	}
	for _, m := range []string{"2026-07", "2026-08", "2026-09", "2026-10"} {
		add(m+"-10", -40000, "Food & Drink")
	}
	add("2026-11-05", -12000, "Food & Drink")
	add("2026-10-03", -11000, "Food & Drink") // October by the 22nd: 51000
	add("2026-11-01", 500000, "Income")

	var foodID int64
	if err := conn.QueryRow(`SELECT id FROM categories WHERE name = 'Food & Drink'`).Scan(&foodID); err != nil {
		t.Fatal(err)
	}
	if err := bud.SetDefault(ctx, foodID, 30000, ""); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Get(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Month.String() != "2026-11" || got.ThroughDay != 22 || got.StreakThrough.String() != "2026-10" {
		t.Fatalf("got = %+v", got)
	}
	if len(got.TopCategories) != 1 || got.TopCategories[0].AmountCents != 12000 || got.TopCategories[0].PreviousCents != 51000 {
		t.Errorf("top = %+v", got.TopCategories)
	}
	// July-September over by 10000 each, October by 21000.
	if len(got.Overspending) != 1 || got.Overspending[0].StreakMonths != 4 || got.Overspending[0].Since.String() != "2026-07" ||
		got.Overspending[0].OverCents != 51000 {
		t.Errorf("overspending = %+v", got.Overspending)
	}
	if got.Savings.Month.SavedCents != 488000 || got.Savings.Since != "2026-07-10" {
		t.Errorf("savings = %+v", got.Savings)
	}

	// A past month counts itself as the latest full month.
	oct, err := svc.Get(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if oct.ThroughDay != 0 || oct.StreakThrough.String() != "2026-10" || len(oct.Overspending) != 1 {
		t.Errorf("october = %+v", oct)
	}
	aug, _ := svc.Get(ctx, "2026-08")
	if len(aug.Overspending) != 0 {
		t.Errorf("august streak is only 2 months: %+v", aug.Overspending)
	}

	for _, bad := range []string{"2026-12", "2026-13", "nov"} {
		var ve *ValidationError
		if _, err := svc.Get(ctx, bad); !errors.As(err, &ve) {
			t.Errorf("month %q: err = %v", bad, err)
		}
	}
}
