package reports

import (
	"reflect"
	"testing"

	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

var (
	food      = &transactions.Category{ID: 1, Name: "Food & Drink", Kind: "expense"}
	travel    = &transactions.Category{ID: 2, Name: "Travel", Kind: "expense"}
	shopping  = &transactions.Category{ID: 3, Name: "General Merchandise", Kind: "expense"}
	loanPay   = &transactions.Category{ID: 4, Name: "Loan Payments", Kind: "expense"}
	income    = &transactions.Category{ID: 5, Name: "Income", Kind: "income"}
	transfer  = &transactions.Category{ID: 6, Name: "Transfer Out", Kind: "transfer"}
	cardPay   = &transactions.Category{ID: 7, Name: "Credit Card Payment", Kind: "transfer"}
	checking  = int64(10)
	card      = int64(20)
	savings   = int64(30)
	mortgage  = int64(40)
	checking2 = int64(50)
)

func tx(account int64, date string, cents int64, cat *transactions.Category, flow, name, key string) transactions.Transaction {
	return transactions.Transaction{AccountID: account, Date: date, AmountCents: cents, Category: cat, Flow: flow, Name: name, MerchantKey: key}
}

// fixture is one month with every case SKILLS.md asks for. Expected totals:
//
//	spending: 4000 + 2500 + 1500(pending) - 1000(refund) + 120000(mortgage)
//	          + 3000 + 2000 - 5000(travel refund > purchase) + 700(uncategorized) = 127700
//	income:   500000
//	sent to people: 2500; received from people: 4000
func fixture() []transactions.Transaction {
	S, I := transfers.FlowSpending, transfers.FlowIncome
	TI, TE, X := transfers.FlowTransferInternal, transfers.FlowTransferExternal, transfers.FlowExcluded
	return []transactions.Transaction{
		tx(card, "2026-11-01", -4000, food, S, "Starbucks", "m:starbucks"),
		tx(card, "2026-11-03", -2500, food, S, "Starbucks", "m:starbucks"),
		tx(card, "2026-11-28", -1500, food, S, "Blue Bottle", "m:blue bottle"), // pending: counts
		tx(card, "2026-11-05", 1000, food, S, "Starbucks", "m:starbucks"),      // refund offsets
		tx(checking, "2026-11-01", 500000, income, I, "Payroll", "d:payroll"),
		// Card payment: both sides internal, never spending.
		tx(checking, "2026-11-10", -80000, cardPay, TI, "Amex payment", "d:amex"),
		tx(card, "2026-11-11", 80000, cardPay, TI, "Payment thank you", "d:payment"),
		// Paired transfer between own accounts.
		tx(checking, "2026-11-12", -50000, transfer, TI, "To savings", "d:to savings"),
		tx(savings, "2026-11-12", 50000, transfer, TI, "From checking", "d:from checking"),
		// Loan payment: paying side is spending, loan side internal.
		tx(checking, "2026-11-15", -120000, loanPay, S, "Mortgage", "d:mortgage"),
		tx(mortgage, "2026-11-15", 120000, loanPay, TI, "Payment", "d:payment"),
		// Zelle to and from people.
		tx(checking, "2026-11-16", -2500, transfer, TE, "Zelle to Jane", "d:zelle jane"),
		tx(checking, "2026-11-17", 4000, transfer, TE, "Zelle from John", "d:zelle john"),
		// Hidden and removed: excluded everywhere.
		tx(card, "2026-11-18", -99999, food, X, "Hidden", "m:hidden"),
		tx(card, "2026-11-19", -88888, food, X, "Removed", "m:removed"),
		// A category whose refund exceeds its purchases nets negative.
		tx(card, "2026-11-20", -3000, shopping, S, "Target", "m:target"),
		tx(checking2, "2026-11-21", -2000, shopping, S, "Target", "m:target"),
		tx(card, "2026-11-22", -2000, travel, S, "Airline", "m:airline"),
		tx(card, "2026-11-23", 7000, travel, S, "Airline", "m:airline"),
		// No category and no merchant key.
		tx(card, "2026-11-24", -700, nil, S, "MISC 1", ""),
	}
}

func TestSummarize(t *testing.T) {
	got := Summarize(fixture())
	want := Totals{IncomeCents: 500000, SpendingCents: 127700, SentToPeopleCents: 2500, ReceivedFromPeopleCents: 4000}
	if got != want {
		t.Fatalf("Summarize = %+v, want %+v", got, want)
	}
	if got.NetSavingsCents() != 500000-127700 {
		t.Errorf("net savings = %d", got.NetSavingsCents())
	}
	if got.NetCashFlowCents() != 500000-127700+4000-2500 {
		t.Errorf("net cash flow = %d", got.NetCashFlowCents())
	}
	if (Summarize(nil) != Totals{}) {
		t.Error("empty month should be all zeros")
	}
}

func TestSpendingByCategory(t *testing.T) {
	type row struct {
		name  string
		cents int64
		n     int
	}
	var got []row
	for _, c := range SpendingByCategory(fixture()) {
		name := "<none>"
		if c.Category != nil {
			name = c.Category.Name
		}
		got = append(got, row{name, c.AmountCents, c.TransactionCount})
	}
	want := []row{
		{"Loan Payments", 120000, 1},
		{"Food & Drink", 7000, 4}, // 4000 + 2500 + 1500 - 1000
		{"General Merchandise", 5000, 2},
		{"<none>", 700, 1},
		{"Travel", -5000, 2}, // refund larger than the purchase
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SpendingByCategory =\n %+v\nwant\n %+v", got, want)
	}

	inc := IncomeByCategory(fixture())
	if len(inc) != 1 || inc[0].Category != income || inc[0].AmountCents != 500000 {
		t.Fatalf("IncomeByCategory = %+v", inc)
	}
}

func TestByAccount(t *testing.T) {
	got := ByAccount(fixture())
	want := []AccountTotal{
		{AccountID: checking, SpendingCents: 120000, IncomeCents: 500000},
		{AccountID: card, SpendingCents: 5700}, // card purchases count on the card
		{AccountID: checking2, SpendingCents: 2000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ByAccount = %+v, want %+v", got, want)
	}
}

func TestTopMerchants(t *testing.T) {
	got := TopMerchants(fixture(), 3)
	want := []MerchantTotal{
		{Name: "Mortgage", SpendingCents: 120000, TransactionCount: 1},
		{Name: "Starbucks", SpendingCents: 5500, TransactionCount: 3},
		{Name: "Target", SpendingCents: 5000, TransactionCount: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TopMerchants = %+v, want %+v", got, want)
	}
	for _, m := range TopMerchants(fixture(), 100) {
		if m.Name == "Airline" || m.Name == "Hidden" || m.Name == "Zelle to Jane" {
			t.Errorf("unexpected merchant %+v", m)
		}
	}

	// The most recent name wins (e.g. after a display-name change).
	renamed := []transactions.Transaction{
		tx(card, "2026-11-01", -100, food, transfers.FlowSpending, "SBUX 1", "m:starbucks"),
		tx(card, "2026-11-09", -100, food, transfers.FlowSpending, "Coffee", "m:starbucks"),
	}
	if got := TopMerchants(renamed, 5); len(got) != 1 || got[0].Name != "Coffee" || got[0].SpendingCents != 200 {
		t.Fatalf("grouping by key: %+v", got)
	}
}

func TestParseMonth(t *testing.T) {
	m, err := ParseMonth("2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if m.FirstDay() != "2026-02-01" || m.LastDay() != "2026-02-28" || m.Add(-2).String() != "2025-12" || m.Add(11).String() != "2027-01" {
		t.Fatalf("month math: %s %s %s %s", m.FirstDay(), m.LastDay(), m.Add(-2), m.Add(11))
	}
	if leap, _ := ParseMonth("2028-02"); leap.LastDay() != "2028-02-29" {
		t.Fatalf("leap year: %s", leap.LastDay())
	}
	if !m.Contains("2026-02-28") || m.Contains("2026-03-01") {
		t.Fatal("Contains")
	}
	for _, bad := range []string{"", "2026-13", "2026-1", "26-01", "2026-01-01", "2026/01", "abcd-ef"} {
		if _, err := ParseMonth(bad); err == nil {
			t.Errorf("ParseMonth(%q) accepted", bad)
		}
	}
}
