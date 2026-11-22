package recurring

import (
	"testing"
	"time"

	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

var today = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

func dep(key, date string, cents int64) transactions.Transaction {
	return transactions.Transaction{MerchantKey: key, Name: key, Date: date, AmountCents: cents, Flow: transfers.FlowIncome}
}

// every returns n deposits of cents, days apart, the last one on last.
func every(key, last string, days, n int, cents int64) []transactions.Transaction {
	end, _ := time.Parse("2006-01-02", last)
	var out []transactions.Transaction
	for i := n - 1; i >= 0; i-- {
		out = append(out, dep(key, end.AddDate(0, 0, -days*i).Format("2006-01-02"), cents))
	}
	return out
}

func TestDetect(t *testing.T) {
	var txns []transactions.Transaction
	txns = append(txns, every("m:acme payroll", "2026-11-14", 14, 12, 200000)...) // biweekly paycheck
	txns = append(txns, every("m:side gig", "2026-11-01", 30, 5, 50000)...)       // monthly
	txns = append(txns, every("m:old job", "2026-06-15", 14, 10, 150000)...)      // stopped in June
	txns = append(txns,
		dep("m:venmo", "2026-08-03", 2000), dep("m:venmo", "2026-08-09", 4000), // scattered
		dep("m:venmo", "2026-10-30", 1500), dep("m:venmo", "2026-11-02", 2500),
		dep("m:refund", "2026-10-01", 900), dep("m:refund", "2026-11-01", 900), // only twice
	)
	// Same-day split paycheck counts once, combined.
	txns = append(txns, every("m:split", "2026-11-07", 14, 6, 100000)...)
	txns = append(txns, every("m:split", "2026-11-07", 14, 6, 25000)...)
	// Not income: spending and money in from people are ignored.
	spend := every("m:netflix", "2026-11-10", 30, 6, -1599)
	for i := range spend {
		spend[i].Flow = transfers.FlowSpending
	}
	txns = append(txns, spend...)

	got := Detect(txns, transfers.FlowIncome, true, today)
	type row struct {
		key, cadence string
		n            int
		typical      int64
		monthly      int64
	}
	var rows []row
	for _, s := range got {
		rows = append(rows, row{s.Key, s.Cadence, s.Occurrences, s.TypicalCents, s.MonthlyCents})
	}
	want := []row{
		{"m:acme payroll", Biweekly, 12, 200000, 433333}, // 2,000 × 26 / 12
		{"m:split", Biweekly, 6, 125000, 270833},
		{"m:side gig", Monthly, 5, 50000, 50000},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("series %d = %+v, want %+v", i, rows[i], want[i])
		}
	}

	// The same stream of payments is found when looking for money out.
	out := Detect(txns, transfers.FlowSpending, false, today)
	if len(out) != 1 || out[0].Key != "m:netflix" || out[0].Cadence != Monthly || out[0].MonthlyCents != 1599 {
		t.Errorf("payments = %+v", out)
	}
}

func TestDetectToleratesOneOddGap(t *testing.T) {
	txns := []transactions.Transaction{
		dep("m:pay", "2026-08-01", 100), dep("m:pay", "2026-09-01", 100), dep("m:pay", "2026-09-20", 100),
		dep("m:pay", "2026-10-01", 120), dep("m:pay", "2026-11-01", 100),
	}
	got := Detect(txns, transfers.FlowIncome, true, today)
	if len(got) != 1 || got[0].Cadence != Monthly || got[0].TypicalCents != 100 {
		t.Errorf("got %+v", got)
	}
}

func pay(key, date string, cents int64) transactions.Transaction {
	return transactions.Transaction{MerchantKey: key, Name: key, Date: date, AmountCents: -cents, Flow: transfers.FlowSpending}
}

func TestPayments(t *testing.T) {
	txns := []transactions.Transaction{
		// Yearly: two payments are enough.
		pay("m:prime", "2025-03-02", 13900), pay("m:prime", "2026-03-01", 13900),
		// Quarterly water bill.
		pay("m:water", "2026-02-10", 6000), pay("m:water", "2026-05-11", 6200), pay("m:water", "2026-08-10", 5900),
		pay("m:water", "2026-11-09", 6100),
		// Twice-a-year car insurance.
		pay("m:geico", "2025-06-15", 48000), pay("m:geico", "2025-12-15", 48000), pay("m:geico", "2026-06-15", 51000),
		// Electricity varies by more than 10%.
		pay("m:power", "2026-07-20", 14000), pay("m:power", "2026-08-20", 18000), pay("m:power", "2026-09-20", 12000),
		pay("m:power", "2026-10-20", 9000),
		// Only one quarterly payment: not enough.
		pay("m:once", "2026-09-01", 5000),
		// Yearly cadences don't count as income.
		dep("m:bonus", "2025-03-15", 500000), dep("m:bonus", "2026-03-15", 500000),
	}
	got := Payments(txns, today)
	type row struct {
		key, cadence    string
		typical, yearly int64
		varies          bool
		next            string
	}
	var rows []row
	for _, s := range got {
		rows = append(rows, row{s.Key, s.Cadence, s.TypicalCents, s.YearlyCents, s.Varies, s.Next()})
	}
	want := []row{
		{"m:power", Monthly, 13000, 156000, true, "2026-11-20"},
		{"m:geico", Semiannual, 48000, 96000, false, "2026-12-15"},
		{"m:water", Quarterly, 6050, 24200, false, "2027-02-09"},
		{"m:prime", Yearly, 13900, 13900, false, "2027-03-01"},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("series %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
	if len(got[0].Payments) != 4 || got[0].Payments[3] != (Payment{"2026-10-20", 9000}) {
		t.Errorf("payments = %+v", got[0].Payments)
	}

	if inc := Detect(txns, transfers.FlowIncome, true, today); len(inc) != 0 {
		t.Errorf("yearly deposits counted as recurring income: %+v", inc)
	}
}

func TestExpected(t *testing.T) {
	txns := []transactions.Transaction{
		pay("m:rent", "2026-10-31", 100), pay("m:rent", "2026-11-30", 100), pay("m:rent", "2026-12-31", 100),
		pay("m:gym", "2026-12-01", 10), pay("m:gym", "2026-12-08", 10), pay("m:gym", "2026-12-15", 10),
	}
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	got := map[string]Series{}
	for _, s := range Payments(txns, now) {
		got[s.Key] = s
	}
	end := time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC)
	// The 31st clamps to each month's last day without drifting.
	if e := got["m:rent"].Expected(end); len(e) != 3 || e[0] != "2027-01-31" || e[1] != "2027-02-28" || e[2] != "2027-03-31" {
		t.Errorf("rent = %v", e)
	}
	if e := got["m:gym"].Expected(time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)); len(e) != 3 || e[2] != "2027-01-05" {
		t.Errorf("gym = %v", e)
	}
}
