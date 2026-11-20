package budgets

import (
	"testing"

	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

func TestBuild(t *testing.T) {
	food := transactions.Category{ID: 1, Name: "Food & Drink", Kind: "expense"}
	travel := transactions.Category{ID: 2, Name: "Travel", Kind: "expense"}
	coffee := transactions.Category{ID: 3, Name: "coffee", Kind: "expense", Custom: true}
	gifts := transactions.Category{ID: 4, Name: "Gifts", Kind: "expense", Custom: true}
	inc := transactions.Category{ID: 5, Name: "Income", Kind: "income"}
	xfer := transactions.Category{ID: 6, Name: "Transfer Out", Kind: "transfer"}
	cats := []transactions.Category{food, travel, coffee, gifts, inc, xfer}

	S := transfers.FlowSpending
	txn := func(cents int64, c *transactions.Category, flow string) transactions.Transaction {
		return transactions.Transaction{Date: "2026-11-05", AmountCents: cents, Category: c, Flow: flow}
	}
	txns := []transactions.Transaction{
		txn(-45000, &food, S),
		txn(-20000, &food, S),
		txn(5000, &food, S), // refund
		txn(-30000, &travel, S),
		txn(-1200, &coffee, S),
		txn(-9900, &gifts, S),
		txn(-700, nil, S),      // uncategorized
		txn(-150000, &xfer, S), // paying side of a loan transfer: spending, but not budgetable
		txn(-99999, &food, transfers.FlowExcluded),
		txn(400000, &inc, transfers.FlowIncome),
	}
	defaults := []db.ListBudgetDefaultsRow{
		{CategoryID: food.ID, AmountCents: 50000},
		{CategoryID: travel.ID, AmountCents: 20000},
		{CategoryID: coffee.ID, AmountCents: 0},
		{CategoryID: inc.ID, AmountCents: 999}, // ignored: not an expense category
	}
	overrides := []db.ListBudgetOverridesRow{
		{CategoryID: travel.ID, AmountCents: 100000}, // December trip, say
	}
	m, _ := reports.ParseMonth("2026-11")
	got := build(m, cats, defaults, overrides, txns)

	type row struct {
		name               string
		def, ovr, bud, rem *int64
		spent              int64
	}
	p := ptr
	want := []row{
		{"coffee", p(0), nil, p(0), p(-1200), 1200},                 // $0 budget, over
		{"Food & Drink", p(50000), nil, p(50000), p(-10000), 60000}, // over by $100
		{"Gifts", nil, nil, nil, nil, 9900},                         // no budget
		{"Travel", p(20000), p(100000), p(100000), p(70000), 30000}, // override wins
	}
	if len(got.Categories) != len(want) {
		t.Fatalf("categories = %d, want %d (expense only): %+v", len(got.Categories), len(want), got.Categories)
	}
	eq := func(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	for i, w := range want {
		g := got.Categories[i]
		if g.Category.Name != w.name || !eq(g.DefaultCents, w.def) || !eq(g.OverrideCents, w.ovr) ||
			!eq(g.BudgetedCents, w.bud) || !eq(g.RemainingCents, w.rem) || g.SpentCents != w.spent {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}

	wantTotals := Totals{
		BudgetedCents:           150000, // 50000 + 100000 + 0
		SpentCents:              60000 + 30000 + 1200 + 9900 + 700 + 150000,
		SpentInBudgetedCents:    60000 + 30000 + 1200,
		RemainingCents:          150000 - 91200,
		UnbudgetedSpendingCents: 9900 + 700 + 150000,
	}
	if got.Totals != wantTotals {
		t.Fatalf("totals = %+v, want %+v", got.Totals, wantTotals)
	}
}

func TestBuildEmptyMonth(t *testing.T) {
	m, _ := reports.ParseMonth("2026-11")
	food := transactions.Category{ID: 1, Name: "Food & Drink", Kind: "expense"}
	got := build(m, []transactions.Category{food}, []db.ListBudgetDefaultsRow{{CategoryID: 1, AmountCents: 50000}}, nil, nil)
	c := got.Categories[0]
	if c.SpentCents != 0 || *c.RemainingCents != 50000 || got.Totals.RemainingCents != 50000 || got.Totals.SpentCents != 0 {
		t.Fatalf("empty month: %+v %+v", c, got.Totals)
	}
}
