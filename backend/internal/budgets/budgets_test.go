package budgets

import (
	"testing"
	"time"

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
	defaults := []db.ListBudgetDefaultsAsOfRow{
		{CategoryID: food.ID, AmountCents: 50000},
		{CategoryID: travel.ID, AmountCents: 20000},
		{CategoryID: coffee.ID, AmountCents: 0},
		{CategoryID: inc.ID, AmountCents: 999}, // ignored: not an expense category
	}
	overrides := []db.ListBudgetOverridesRow{
		{CategoryID: travel.ID, AmountCents: 100000}, // December trip, say
	}
	m, _ := reports.ParseMonth("2026-11")
	got := build(m, Period{Status: PeriodPast, DaysInMonth: 30, DaysElapsed: 30}, 80, cats, defaults, overrides, txns)

	type row struct {
		name               string
		def, ovr, bud, rem *int64
		spent              int64
	}
	p := ptr
	want := []row{
		// Largest budget first, then $0, then no budget.
		{"Travel", p(20000), p(100000), p(100000), p(70000), 30000}, // override wins
		{"Food & Drink", p(50000), nil, p(50000), p(-10000), 60000}, // over by $100
		{"coffee", p(0), nil, p(0), p(-1200), 1200},                 // $0 budget, over
		{"Gifts", nil, nil, nil, nil, 9900},                         // no budget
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
		BudgetedCents:            150000, // 50000 + 100000 + 0
		SpentCents:               60000 + 30000 + 1200 + 9900 + 700 + 150000,
		SpentInBudgetedCents:     60000 + 30000 + 1200,
		RemainingCents:           150000 - 91200,
		UnbudgetedSpendingCents:  9900 + 700 + 150000,
		ProjectedInBudgetedCents: 60000 + 30000 + 1200,
	}
	if got.Totals != wantTotals {
		t.Fatalf("totals = %+v, want %+v", got.Totals, wantTotals)
	}
	// Over budget: Food & Drink by $100, coffee by $12; largest first.
	if len(got.TopOver) != 2 || got.TopOver[0].Category.Name != "Food & Drink" || got.TopOver[0].OverCents != 10000 ||
		got.TopOver[1].Category.Name != "coffee" || got.TopOver[1].OverCents != 1200 {
		t.Fatalf("top over = %+v", got.TopOver)
	}
	alerts := map[string]string{}
	for _, c := range got.Categories {
		alerts[c.Category.Name] = c.Alert
	}
	want2 := map[string]string{"coffee": AlertReached, "Food & Drink": AlertReached, "Gifts": AlertNone, "Travel": AlertNone}
	for k, v := range want2 {
		if alerts[k] != v {
			t.Errorf("alert %s = %q, want %q", k, alerts[k], v)
		}
	}
}

func TestSortByBudget(t *testing.T) {
	p := ptr
	cb := func(name string, b *int64) CategoryBudget {
		return CategoryBudget{Category: transactions.Category{Name: name}, BudgetedCents: b}
	}
	cs := []CategoryBudget{
		cb("Unset b", nil), cb("zero", p(0)), cb("Rent", p(150000)), cb("unset A", nil),
		cb("Gas", p(20000)), cb("dining", p(20000)), cb("Groceries", p(60000)),
	}
	sortByBudget(cs)
	want := []string{"Rent", "Groceries", "dining", "Gas", "zero", "unset A", "Unset b"}
	for i, w := range want {
		if cs[i].Category.Name != w {
			t.Fatalf("order = %v, want %v", names(cs), want)
		}
	}
}

func names(cs []CategoryBudget) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Category.Name
	}
	return out
}

func TestTopOverKeepsThree(t *testing.T) {
	m, _ := reports.ParseMonth("2026-11")
	var cats []transactions.Category
	var defaults []db.ListBudgetDefaultsAsOfRow
	var txns []transactions.Transaction
	for i := int64(1); i <= 5; i++ {
		c := transactions.Category{ID: i, Name: string(rune('A' + i)), Kind: "expense"}
		cats = append(cats, c)
		defaults = append(defaults, db.ListBudgetDefaultsAsOfRow{CategoryID: i, AmountCents: 1000})
		txns = append(txns, transactions.Transaction{Date: "2026-11-02", AmountCents: -(1000 + i*100), Category: &cats[len(cats)-1], Flow: transfers.FlowSpending})
	}
	got := build(m, Period{Status: PeriodPast, DaysInMonth: 30, DaysElapsed: 30}, 80, cats, defaults, nil, txns)
	if len(got.TopOver) != 3 || got.TopOver[0].OverCents != 500 || got.TopOver[2].OverCents != 300 {
		t.Fatalf("top over = %+v", got.TopOver)
	}
}

func TestAlertFor(t *testing.T) {
	p := ptr
	cases := []struct {
		budget *int64
		spent  int64
		want   string
	}{
		{nil, 5000, AlertNone},
		{p(10000), 0, AlertNone},
		{p(10000), 7999, AlertNone},
		{p(10000), 8000, AlertNear},
		{p(10000), 9999, AlertNear},
		{p(10000), 10000, AlertReached},
		{p(10000), 12000, AlertReached},
		{p(0), 1, AlertReached},
		{p(0), 0, AlertNone},
		{p(10000), -500, AlertNone}, // net refund
	}
	for _, c := range cases {
		if got := alertFor(c.budget, c.spent, 80); got != c.want {
			t.Errorf("alertFor(%v, %d) = %q, want %q", c.budget, c.spent, got, c.want)
		}
	}
	// A lower setting flags earlier.
	for _, c := range []struct {
		spent int64
		want  string
	}{{6499, AlertNone}, {6500, AlertNear}, {9999, AlertNear}, {10000, AlertReached}} {
		if got := alertFor(p(10000), c.spent, 65); got != c.want {
			t.Errorf("alertFor(65%%, %d) = %q, want %q", c.spent, got, c.want)
		}
	}
}

func TestPeriodAndProjection(t *testing.T) {
	now := time.Date(2026, 11, 20, 15, 0, 0, 0, time.Local)
	month := func(s string) reports.Month { m, _ := reports.ParseMonth(s); return m }
	if p := periodOf(month("2026-11"), now); p != (Period{PeriodCurrent, 30, 20}) {
		t.Errorf("current = %+v", p)
	}
	if p := periodOf(month("2026-02"), now); p != (Period{PeriodPast, 28, 28}) {
		t.Errorf("past = %+v", p)
	}
	if p := periodOf(month("2027-01"), now); p != (Period{PeriodFuture, 31, 0}) {
		t.Errorf("future = %+v", p)
	}
	cur := Period{PeriodCurrent, 30, 20}
	if got := project(40000, cur); got != 60000 {
		t.Errorf("project current = %d, want 60000", got)
	}
	if got := project(40000, Period{PeriodPast, 30, 30}); got != 40000 {
		t.Errorf("project past = %d", got)
	}
	if got := project(40000, Period{PeriodFuture, 30, 0}); got != 40000 {
		t.Errorf("project future = %d", got)
	}
}

func TestBuildEmptyMonth(t *testing.T) {
	m, _ := reports.ParseMonth("2026-11")
	food := transactions.Category{ID: 1, Name: "Food & Drink", Kind: "expense"}
	got := build(m, Period{Status: PeriodFuture, DaysInMonth: 30}, 80, []transactions.Category{food}, []db.ListBudgetDefaultsAsOfRow{{CategoryID: 1, AmountCents: 50000}}, nil, nil)
	c := got.Categories[0]
	if c.SpentCents != 0 || *c.RemainingCents != 50000 || got.Totals.RemainingCents != 50000 || got.Totals.SpentCents != 0 {
		t.Fatalf("empty month: %+v %+v", c, got.Totals)
	}
}
