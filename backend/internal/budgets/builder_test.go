package budgets

import (
	"testing"
	"time"

	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

func TestSplitDollars(t *testing.T) {
	cases := []struct {
		total   int64
		weights []int64
		want    []int64
	}{
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},   // remainders go to the largest first, then in order
		{1000, []int64{3000, 1000}, []int64{750, 250}}, // proportional
		{10, []int64{0, 5}, []int64{0, 10}},            // no weight, no share
		{5, []int64{0, 0}, nil},                        // nothing to go on
		{0, []int64{2, 3}, []int64{0, 0}},
	}
	for _, c := range cases {
		got := splitDollars(c.total, c.weights)
		if len(got) != len(c.want) {
			t.Errorf("splitDollars(%d, %v) = %v, want %v", c.total, c.weights, got, c.want)
			continue
		}
		var sum int64
		for i := range got {
			sum += got[i]
			if got[i] != c.want[i] {
				t.Errorf("splitDollars(%d, %v) = %v, want %v", c.total, c.weights, got, c.want)
				break
			}
		}
		if c.want != nil && c.total > 0 && sum != c.total {
			t.Errorf("parts of %d add to %d", c.total, sum)
		}
	}
}

// builderFixture: rent (needs), dining (wants), brokerage (savings), gifts
// (wants, never used), with spending in Sep and Oct 2026 and a biweekly
// paycheck. The month being built is November.
func builderFixture(t *testing.T, firstDate string) Builder {
	t.Helper()
	rent := transactions.Category{ID: 1, Name: "Rent & Utilities", Kind: "expense", BudgetGroup: "needs"}
	dining := transactions.Category{ID: 2, Name: "Food & Drink", Kind: "expense", BudgetGroup: "wants"}
	brokerage := transactions.Category{ID: 3, Name: "Brokerage", Kind: "expense", BudgetGroup: "savings"}
	gifts := transactions.Category{ID: 4, Name: "Gifts", Kind: "expense", BudgetGroup: "wants"}
	income := transactions.Category{ID: 5, Name: "Income", Kind: "income"}
	S, I := transfers.FlowSpending, transfers.FlowIncome
	tx := func(date string, cents int64, c *transactions.Category, flow string) transactions.Transaction {
		return transactions.Transaction{Date: date, AmountCents: cents, Category: c, Flow: flow, MerchantKey: "m:" + c.Name, Name: c.Name}
	}
	var txns []transactions.Transaction
	for _, m := range []string{"2026-09", "2026-10"} {
		txns = append(txns,
			tx(m+"-01", -150000, &rent, S),
			tx(m+"-10", -30000, &dining, S),
			tx(m+"-20", -50000, &brokerage, S),
		)
	}
	txns = append(txns, tx("2026-10-25", 6000, &dining, S)) // a refund lowers October's dining
	for _, d := range []string{"2026-09-04", "2026-09-18", "2026-10-02", "2026-10-16", "2026-10-30", "2026-11-13"} {
		txns = append(txns, tx(d, 200000, &income, I))
	}
	txns = append(txns, tx("2026-11-03", -20000, &dining, S)) // this month: not in the averages

	m, _ := reports.ParseMonth("2026-11")
	current := MonthBudget{Categories: []CategoryBudget{
		{Category: rent, BudgetedCents: ptr(140000)},
		{Category: dining},
		{Category: brokerage},
		{Category: gifts, BudgetedCents: ptr(5000)},
	}}
	return buildBuilder(m, firstDate, current, txns, time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC))
}

func TestBuilderHistory(t *testing.T) {
	b := builderFixture(t, "2026-09-01")
	if b.HistoryMonths != 2 { // data starts in September: Sep and Oct only
		t.Fatalf("HistoryMonths = %d, want 2", b.HistoryMonths)
	}
	in := b.Income
	if in.LastMonthCents != 600000 || in.Average3Cents != 500000 || in.Average6Cents != 500000 {
		t.Errorf("income last/avg3/avg6 = %d/%d/%d, want 600000/500000/500000", in.LastMonthCents, in.Average3Cents, in.Average6Cents)
	}
	if len(in.RecurringDeposits) != 1 || in.RecurringMonthlyCents != 433333 {
		t.Errorf("recurring = %+v, monthly %d", in.RecurringDeposits, in.RecurringMonthlyCents)
	}
	byName := map[string]BuilderCategory{}
	for _, c := range b.Categories {
		byName[c.Category.Name] = c
	}
	if names := []string{b.Categories[0].Category.Name, b.Categories[3].Category.Name}; names[0] != "Brokerage" || names[1] != "Rent & Utilities" {
		t.Errorf("categories not sorted by name: %v", names)
	}
	d := byName["Food & Drink"]
	if d.LastMonthCents != 24000 || d.Average3Cents != 27000 || d.TransactionCount != 3 {
		t.Errorf("dining = %+v", d)
	}
	if r := byName["Rent & Utilities"]; r.Average6Cents != 150000 || *r.CurrentBudgetCents != 140000 {
		t.Errorf("rent = %+v", r)
	}

	// With data going back further, the averages divide by the full window.
	if b := builderFixture(t, "2025-01-01"); b.HistoryMonths != 6 || b.Income.Average3Cents != 333333 {
		t.Errorf("full window: months %d, income avg3 %d", b.HistoryMonths, b.Income.Average3Cents)
	}
	if b := builderFixture(t, ""); b.HistoryMonths != 0 || b.Income.Average3Cents != 0 {
		t.Errorf("no data: months %d, income avg3 %d", b.HistoryMonths, b.Income.Average3Cents)
	}
}

func TestBuilderSuggestions(t *testing.T) {
	suggested := func(b Builder) map[string]*int64 {
		m := map[string]*int64{}
		for _, c := range b.Categories {
			m[c.Category.Name] = c.SuggestedCents
		}
		return m
	}
	val := func(p *int64) any {
		if p == nil {
			return nil
		}
		return *p
	}

	b := builderFixture(t, "2026-09-01")
	b.IncomeCents = 500000
	suggest(&b, Template503020)
	if b.Targets == nil || *b.Targets != (GroupAmounts{250000, 150000, 100000}) {
		t.Fatalf("targets = %+v", b.Targets)
	}
	s := suggested(b)
	// Each group's whole target goes to its categories with history; Gifts has
	// none, so no suggestion.
	for name, want := range map[string]any{
		"Rent & Utilities": int64(250000), "Food & Drink": int64(150000), "Brokerage": int64(100000), "Gifts": nil,
	} {
		if got := val(s[name]); got != want {
			t.Errorf("50/30/20 %s = %v, want %v", name, got, want)
		}
	}

	suggest(&b, Template702010)
	if *b.Targets != (GroupAmounts{350000, 100000, 50000}) {
		t.Errorf("70/20/10 targets = %+v", *b.Targets)
	}

	suggest(&b, TemplateZeroBased)
	s = suggested(b)
	if b.Targets != nil {
		t.Errorf("zero-based has no targets: %+v", b.Targets)
	}
	// Dining's 6-month average ($270.00) as whole dollars; Gifts keeps its budget.
	for name, want := range map[string]any{"Food & Drink": int64(27000), "Gifts": int64(5000), "Rent & Utilities": int64(150000)} {
		if got := val(s[name]); got != want {
			t.Errorf("zero-based %s = %v, want %v", name, got, want)
		}
	}

	suggest(&b, TemplateNone)
	s = suggested(b)
	if val(s["Rent & Utilities"]) != int64(140000) || s["Food & Drink"] != nil {
		t.Errorf("none: rent %v, dining %v", val(s["Rent & Utilities"]), val(s["Food & Drink"]))
	}
}
