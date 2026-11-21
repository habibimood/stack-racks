package budgets

import (
	"context"
	"testing"
	"time"

	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
)

// TestRecurringBudgetHistory checks that recurring budgets take effect from a
// month: changes keep past months as they were, unless applied to all months.
func TestRecurringBudgetHistory(t *testing.T) {
	ctx := context.Background()
	conn := dbtest.New(t)
	txns := transactions.NewService(conn)
	svc := NewService(conn, txns, reports.NewService(conn, txns))

	cats, err := txns.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var food int64
	for _, c := range cats {
		if c.Name == "Food & Drink" {
			food = c.ID
		}
	}
	at := func(y int, m time.Month, d int) {
		svc.SetNow(func() time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.Local) })
	}
	budget := func(month string) *int64 {
		t.Helper()
		b, err := svc.Month(ctx, month)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range b.Categories {
			if c.Category.ID == food {
				return c.BudgetedCents
			}
		}
		t.Fatalf("no food row")
		return nil
	}
	expect := func(step string, want map[string]int64) {
		t.Helper()
		for month, cents := range want {
			got := budget(month)
			if cents < 0 {
				if got != nil {
					t.Errorf("%s: %s budget = %d, want none", step, month, *got)
				}
				continue
			}
			if got == nil || *got != cents {
				t.Errorf("%s: %s budget = %v, want %d", step, month, got, cents)
			}
		}
	}
	const none = -1

	// The first recurring budget also covers past months.
	at(2026, 11, 15)
	if err := svc.SetDefault(ctx, food, 30000, ""); err != nil {
		t.Fatal(err)
	}
	expect("first", map[string]int64{"2025-01": 30000, "2026-11": 30000, "2027-06": 30000})

	// A later change starts in its month; earlier months keep $300.
	at(2027, 1, 10)
	if err := svc.SetDefault(ctx, food, 40000, AppliesFromThisMonth); err != nil {
		t.Fatal(err)
	}
	expect("change", map[string]int64{"2026-12": 30000, "2027-01": 40000, "2027-03": 40000})

	// Changing it again in the same month replaces that month's amount.
	if err := svc.SetDefault(ctx, food, 45000, ""); err != nil {
		t.Fatal(err)
	}
	expect("same month", map[string]int64{"2026-12": 30000, "2027-01": 45000})

	// Removing it ends it from this month on.
	if err := svc.ClearDefault(ctx, food); err != nil {
		t.Fatal(err)
	}
	expect("cleared", map[string]int64{"2026-12": 30000, "2027-01": none, "2027-05": none})

	// Set again after removal: starts this month, the past stays.
	if err := svc.SetDefault(ctx, food, 20000, ""); err != nil {
		t.Fatal(err)
	}
	expect("re-set", map[string]int64{"2026-12": 30000, "2027-01": 20000})

	// All months rewrites history.
	if err := svc.SetDefault(ctx, food, 50000, AppliesFromAllMonths); err != nil {
		t.Fatal(err)
	}
	expect("all months", map[string]int64{"2025-01": 50000, "2026-12": 50000, "2027-01": 50000})

	// A one-month override still wins, in the past too.
	if err := svc.SetOverride(ctx, food, "2026-10", 1000); err != nil {
		t.Fatal(err)
	}
	expect("override", map[string]int64{"2026-10": 1000, "2026-11": 50000})

	// Clearing a budget whose only history starts this month leaves none at all.
	at(2027, 2, 1)
	if err := svc.SetDefault(ctx, food, 7000, AppliesFromAllMonths); err != nil {
		t.Fatal(err)
	}
	if err := svc.ClearDefault(ctx, food); err != nil {
		t.Fatal(err)
	}
	expect("cleared all", map[string]int64{"2027-01": 7000, "2027-02": none})

	if err := svc.SetDefault(ctx, food, 100, "someday"); err == nil {
		t.Error("bad applies_from accepted")
	}

	// History: oldest first, ending at the month asked for.
	h, err := svc.History(ctx, "2027-01", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 3 || h[0].Month.String() != "2026-11" || h[2].Month.String() != "2027-01" || h[2].BudgetedCents != 7000 {
		t.Fatalf("history = %+v", h)
	}
	for _, n := range []int{0, 25} {
		if _, err := svc.History(ctx, "2027-01", n); err == nil {
			t.Errorf("history months=%d accepted", n)
		}
	}
}
