// Package alerts decides what deserves a phone notification right now: a
// budget at its alert percent or past it, a bill due soon or late, a bank
// that needs the owner to log in again, and a bank sync that finished. The Android app polls it and shows
// each key once; it writes the words itself (money is formatted on the client).
package alerts

import (
	"context"
	"fmt"
	"time"

	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/bills"
	"personalfinance/backend/internal/budgets"
)

// Alert kinds.
const (
	KindBudgetNear    = "budget_near"    // a category reached the alert percent
	KindBudgetReached = "budget_reached" // a category used its whole budget or more
	KindBillDue       = "bill_due"       // a bill is expected within DueSoonDays
	KindBillLate      = "bill_late"      // a bill was expected and no payment showed up
	KindBankLogin     = "bank_login"     // Plaid needs the owner to log in to a bank again
	KindSyncComplete  = "sync_complete"  // a bank sync finished (scheduled or Sync now)
)

// SyncWindow is how far back finished syncs are reported. The phone polls
// every 6 hours, so this covers a phone that was offline for a while without
// piling up old news.
const SyncWindow = 48 * time.Hour

// DueSoonDays is how far ahead a bill counts as due soon (today included).
const DueSoonDays = 2

// Alert is one notification-worthy condition. Key is stable for the same
// event, so the phone notifies once per key.
type Alert struct {
	Key  string
	Kind string
	// Name is the category, bill, or bank.
	Name string
	// AmountCents: spent so far (budget) or the bill's typical amount; 0 for banks.
	AmountCents int64
	// BudgetedCents and Percent are set for budget alerts.
	BudgetedCents int64
	Percent       int64
	// Date is the bill's expected date (YYYY-MM-DD); empty otherwise.
	Date string
	// Month is the budget month (YYYY-MM); empty otherwise.
	Month string
	// TransactionCount is set for sync alerts: transactions newly posted.
	TransactionCount int64
}

type Service struct {
	budgets *budgets.Service
	bills   *bills.Service
	banks   *banksync.Service // nil when Plaid is not configured
	now     func() time.Time
}

func NewService(b *budgets.Service, bl *bills.Service, banks *banksync.Service) *Service {
	return &Service{budgets: b, bills: bl, banks: banks, now: time.Now}
}

// SetNow replaces the clock (tests). The budgets and bills services keep
// their own clocks.
func (s *Service) SetNow(now func() time.Time) { s.now = now }

// List returns the current alerts: budgets, then bills by date, then banks,
// then finished syncs (oldest first).
func (s *Service) List(ctx context.Context) ([]Alert, error) {
	n := s.now()
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)

	mb, err := s.budgets.Month(ctx, today.Format("2006-01"))
	if err != nil {
		return nil, fmt.Errorf("budget month: %w", err)
	}
	// This month's calendar, plus next month's when "due soon" reaches into it.
	this, err := s.bills.Summary(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("bills: %w", err)
	}
	entries := this.Calendar
	if soon := today.AddDate(0, 0, DueSoonDays); soon.Month() != today.Month() {
		next, err := s.bills.Summary(ctx, soon.Format("2006-01"))
		if err != nil {
			return nil, fmt.Errorf("bills next month: %w", err)
		}
		entries = append(entries, next.Calendar...)
	}
	var items []banksync.Item
	var runs []banksync.SyncRun
	if s.banks != nil {
		if items, err = s.banks.ListItems(ctx); err != nil {
			return nil, fmt.Errorf("list items: %w", err)
		}
		if runs, err = s.banks.SyncRunsSince(ctx, n.Add(-SyncWindow)); err != nil {
			return nil, fmt.Errorf("sync runs: %w", err)
		}
	}
	return Build(today, mb, entries, items, runs), nil
}

// Build is the pure part of List. runs are the recent finished syncs, oldest first.
func Build(today time.Time, mb budgets.MonthBudget, calendar []bills.Entry, items []banksync.Item, runs []banksync.SyncRun) []Alert {
	out := []Alert{}
	month := mb.Month.String()
	for _, c := range mb.Categories {
		if c.BudgetedCents == nil {
			continue
		}
		budget := *c.BudgetedCents
		a := Alert{Name: c.Category.Name, AmountCents: c.SpentCents, BudgetedCents: budget, Month: month}
		if budget > 0 {
			a.Percent = c.SpentCents * 100 / budget
		}
		switch c.Alert {
		case budgets.AlertNear:
			a.Kind = KindBudgetNear
		case budgets.AlertReached:
			a.Kind = KindBudgetReached
		default:
			continue
		}
		a.Key = fmt.Sprintf("%s:%s:%d", a.Kind, month, c.Category.ID)
		out = append(out, a)
	}

	todayStr := today.Format("2006-01-02")
	soon := today.AddDate(0, 0, DueSoonDays).Format("2006-01-02")
	seen := map[string]bool{}
	for _, e := range calendar {
		if e.Kind != bills.KindBill {
			continue
		}
		var kind string
		switch {
		case e.Status == bills.StatusLate:
			kind = KindBillLate
		case e.Status == bills.StatusDue && e.Date >= todayStr && e.Date <= soon:
			kind = KindBillDue
		default:
			continue
		}
		key := fmt.Sprintf("%s:%s:%s", kind, e.SeriesID, e.Date)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Alert{Key: key, Kind: kind, Name: e.Name, AmountCents: e.AmountCents, Date: e.Date})
	}

	for _, it := range items {
		if it.Status != "login_required" {
			continue
		}
		name := "Your bank"
		if it.InstitutionName != nil && *it.InstitutionName != "" {
			name = *it.InstitutionName
		}
		// The last good sync marks this outage, so a later break alerts again.
		since := "never"
		if it.LastSyncedAt != nil {
			since = it.LastSyncedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, Alert{Key: fmt.Sprintf("%s:%d:%s", KindBankLogin, it.ID, since), Kind: KindBankLogin, Name: name})
	}

	for _, r := range runs {
		out = append(out, Alert{
			Key:              fmt.Sprintf("%s:%d", KindSyncComplete, r.ID),
			Kind:             KindSyncComplete,
			TransactionCount: int64(r.PostedCount),
		})
	}
	return out
}
