package alerts

import (
	"testing"
	"time"

	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/bills"
	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
)

func ptr[T any](v T) *T { return &v }

func month(t *testing.T, s string) reports.Month {
	t.Helper()
	m, err := reports.ParseMonth(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func line(id int64, name string, budget *int64, spent int64, alert string) budgets.CategoryBudget {
	return budgets.CategoryBudget{Category: transactions.Category{ID: id, Name: name}, BudgetedCents: budget, SpentCents: spent, Alert: alert}
}

func TestBudgetAlerts(t *testing.T) {
	today := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	mb := budgets.MonthBudget{Month: month(t, "2026-11"), Categories: []budgets.CategoryBudget{
		line(1, "Dining", ptr[int64](10_000), 8_250, budgets.AlertNear),
		line(2, "Gas", ptr[int64](5_000), 6_400, budgets.AlertReached),
		line(3, "Rent", ptr[int64](100_000), 10_000, budgets.AlertNone),
		line(4, "Gifts", nil, 9_000, budgets.AlertNone),
		line(5, "Fun", ptr[int64](0), 500, budgets.AlertReached),
	}}
	got := Build(today, mb, nil, nil, nil)
	want := []Alert{
		{Key: "budget_near:2026-11:1", Kind: KindBudgetNear, Name: "Dining", AmountCents: 8_250, BudgetedCents: 10_000, Percent: 82, Month: "2026-11"},
		{Key: "budget_reached:2026-11:2", Kind: KindBudgetReached, Name: "Gas", AmountCents: 6_400, BudgetedCents: 5_000, Percent: 128, Month: "2026-11"},
		{Key: "budget_reached:2026-11:5", Kind: KindBudgetReached, Name: "Fun", AmountCents: 500, BudgetedCents: 0, Percent: 0, Month: "2026-11"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("alert %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBillAlerts(t *testing.T) {
	today := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	cal := []bills.Entry{
		{Date: "2026-11-02", Kind: bills.KindBill, SeriesID: "rent", Name: "Rent", AmountCents: 120_000, Status: bills.StatusLate},
		{Date: "2026-11-05", Kind: bills.KindBill, SeriesID: "gym", Name: "Gym", AmountCents: 3_000, Status: bills.StatusPaid},
		{Date: "2026-11-29", Kind: bills.KindBill, SeriesID: "phone", Name: "Phone", AmountCents: 6_000, Status: bills.StatusDue},
		{Date: "2026-11-30", Kind: bills.KindPaycheck, SeriesID: "pay", Name: "Payroll", AmountCents: 300_000, Status: bills.StatusDue},
		{Date: "2026-12-01", Kind: bills.KindBill, SeriesID: "netflix", Name: "Netflix", AmountCents: 1_549, Status: bills.StatusDue},
		{Date: "2026-12-01", Kind: bills.KindBill, SeriesID: "netflix", Name: "Netflix", AmountCents: 1_549, Status: bills.StatusDue}, // both months' calendars
		{Date: "2026-12-02", Kind: bills.KindBill, SeriesID: "water", Name: "Water", AmountCents: 4_000, Status: bills.StatusDue},
	}
	got := Build(today, budgets.MonthBudget{Month: month(t, "2026-11")}, cal, nil, nil)
	var keys []string
	for _, a := range got {
		keys = append(keys, a.Key)
	}
	want := []string{"bill_late:rent:2026-11-02", "bill_due:phone:2026-11-29", "bill_due:netflix:2026-12-01"}
	if len(keys) != len(want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Errorf("keys %v, want %v", keys, want)
		}
	}
	if got[2].Name != "Netflix" || got[2].AmountCents != 1_549 || got[2].Date != "2026-12-01" {
		t.Errorf("netflix: %+v", got[2])
	}
}

func TestBankAlerts(t *testing.T) {
	synced := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	items := []banksync.Item{
		{ID: 1, InstitutionName: ptr("Chase"), Status: "login_required", LastSyncedAt: &synced},
		{ID: 2, InstitutionName: ptr("Amex"), Status: "ok"},
		{ID: 3, Status: "login_required"},
		{ID: 4, InstitutionName: ptr("BofA"), Status: "error"},
	}
	got := Build(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), budgets.MonthBudget{Month: month(t, "2026-11")}, nil, items, nil)
	if len(got) != 2 ||
		got[0] != (Alert{Key: "bank_login:1:2026-11-18T06:00:00Z", Kind: KindBankLogin, Name: "Chase"}) ||
		got[1] != (Alert{Key: "bank_login:3:never", Kind: KindBankLogin, Name: "Your bank"}) {
		t.Errorf("got %+v", got)
	}
}

func TestBuildSyncRuns(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	runs := []banksync.SyncRun{
		{ID: 7, SyncedAt: at, BankCount: 3, PostedCount: 12},
		{ID: 8, SyncedAt: at.Add(2 * time.Hour), Manual: true, BankCount: 1, PostedCount: 0},
	}
	got := Build(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), budgets.MonthBudget{Month: month(t, "2026-12")}, nil, nil, runs)
	want := []Alert{
		{Key: "sync_complete:7", Kind: KindSyncComplete, TransactionCount: 12},
		{Key: "sync_complete:8", Kind: KindSyncComplete, TransactionCount: 0}, // a sync with nothing new still notifies
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
