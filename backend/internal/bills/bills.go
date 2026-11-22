// Package bills is recurring payments: bills and subscriptions detected from
// spending (package recurring), a calendar of when each is paid or due in a
// month, and the merchants the owner marked "not a bill".
package bills

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/recurring"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

// HistoryMonths is how far back detection looks: the full 730 days the bank
// history holds, so yearly bills are found.
const HistoryMonths = 25

// MonthsAhead is how far ahead the calendar can be shown.
const MonthsAhead = 12

// ErrNotFound: no bill (or dismissed bill) with that id.
var ErrNotFound = errors.New("bill not found")

// ValidationError is a bad month.
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

// Calendar entry statuses.
const (
	StatusPaid = "paid" // a payment on that date
	StatusDue  = "due"  // expected today or later
	StatusLate = "late" // expected before today and not paid yet
)

// Calendar entry kinds. Paychecks (recurring deposits, as the budget builder
// detects them) are on the calendar for viewing only: they are not bills and
// count in no total.
const (
	KindBill     = "bill"
	KindPaycheck = "paycheck"
)

// Bill is one detected recurring payment.
type Bill struct {
	// ID is an opaque id derived from the merchant key.
	ID     string
	Series recurring.Series
	// NextDate is the first expected date after the last payment.
	NextDate string
}

// Entry is one bill or paycheck on one day of the calendar.
type Entry struct {
	Date string
	Kind string // KindBill or KindPaycheck
	// SeriesID is the bill's id, or the paycheck's (same scheme; it can't be
	// dismissed).
	SeriesID    string
	Name        string
	AmountCents int64 // positive; the payment for paid entries, else typical
	Status      string
}

// Dismissed is a merchant marked "not a bill".
type Dismissed struct {
	ID          string
	Name        string
	DismissedAt string
}

// Summary is the recurring payments page for a month.
type Summary struct {
	Month reports.Month
	Today string
	// Bills are the active bills, largest monthly amount first.
	Bills     []Bill
	Calendar  []Entry // bills and paychecks, by date (paychecks first), then name
	Dismissed []Dismissed
	// MonthlyCents and YearlyCents add up every bill.
	MonthlyCents int64
	YearlyCents  int64
	// PaidCents is what the month's paid entries came to; DueCents is what its
	// due and late entries are expected to come to.
	PaidCents int64
	DueCents  int64
}

type Service struct {
	q    *db.Queries
	txns *transactions.Service
	now  func() time.Time
}

func NewService(conn *sql.DB, txns *transactions.Service) *Service {
	return &Service{q: db.New(conn), txns: txns, now: time.Now}
}

// SetNow replaces the clock (tests).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

func (s *Service) today() time.Time {
	n := s.now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ID is the opaque id of a merchant key.
func ID(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:8])
}

// Summary returns the bills and the calendar for month (YYYY-MM; "" means
// this month). Months before this one and more than MonthsAhead after it are
// rejected.
func (s *Service) Summary(ctx context.Context, month string) (Summary, error) {
	today := s.today()
	this, _ := reports.ParseMonth(today.Format("2006-01"))
	m := this
	if month != "" {
		var err error
		if m, err = reports.ParseMonth(month); err != nil {
			return Summary{}, &ValidationError{"month must be a month in YYYY-MM format"}
		}
		if m.String() < this.String() || m.String() > this.Add(MonthsAhead).String() {
			return Summary{}, &ValidationError{fmt.Sprintf("month must be between %s and %s", this, this.Add(MonthsAhead))}
		}
	}
	txns, err := s.history(ctx, this)
	if err != nil {
		return Summary{}, err
	}
	dismissed, err := s.q.ListRecurringDismissals(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("list recurring dismissals: %w", err)
	}
	paychecks := recurring.Detect(txns, transfers.FlowIncome, true, today)
	return build(m, today, recurring.Payments(txns, today), paychecks, dismissed), nil
}

func (s *Service) history(ctx context.Context, this reports.Month) ([]transactions.Transaction, error) {
	return s.txns.Range(ctx, this.Add(-(HistoryMonths - 1)).FirstDay(), this.LastDay())
}

// entries puts a series' payments in month m on the calendar (paid), and the
// dates it is expected in m after its last payment (due or late).
func entries(m reports.Month, today string, ser recurring.Series, kind string) []Entry {
	id := ID(ser.Key)
	var out []Entry
	for _, p := range ser.Payments {
		if m.Contains(p.Date) {
			out = append(out, Entry{p.Date, kind, id, ser.Name, p.Cents, StatusPaid})
		}
	}
	last, _ := time.Parse("2006-01-02", m.LastDay())
	for _, d := range ser.Expected(last) {
		if !m.Contains(d) {
			continue
		}
		status := StatusDue
		if d < today {
			status = StatusLate
		}
		out = append(out, Entry{d, kind, id, ser.Name, ser.TypicalCents, status})
	}
	return out
}

func build(m reports.Month, today time.Time, series, paychecks []recurring.Series, dismissed []db.RecurringDismissal) Summary {
	sum := Summary{Month: m, Today: today.Format("2006-01-02"), Bills: []Bill{}, Calendar: []Entry{}, Dismissed: []Dismissed{}}
	hidden := map[string]bool{}
	for _, d := range dismissed {
		hidden[d.MerchantKey] = true
		sum.Dismissed = append(sum.Dismissed, Dismissed{ID: ID(d.MerchantKey), Name: d.Name, DismissedAt: d.DismissedAt})
	}

	for _, ser := range series {
		if hidden[ser.Key] {
			continue
		}
		sum.Bills = append(sum.Bills, Bill{ID: ID(ser.Key), Series: ser, NextDate: ser.Next()})
		sum.MonthlyCents += ser.MonthlyCents
		sum.YearlyCents += ser.YearlyCents
		for _, e := range entries(m, sum.Today, ser, KindBill) {
			if e.Status == StatusPaid {
				sum.PaidCents += e.AmountCents
			} else {
				sum.DueCents += e.AmountCents
			}
			sum.Calendar = append(sum.Calendar, e)
		}
	}
	// Paychecks are for viewing only: no totals.
	for _, ser := range paychecks {
		sum.Calendar = append(sum.Calendar, entries(m, sum.Today, ser, KindPaycheck)...)
	}
	// By date; on the same day paychecks come first.
	sort.SliceStable(sum.Calendar, func(i, j int) bool {
		a, b := sum.Calendar[i], sum.Calendar[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Kind != b.Kind {
			return a.Kind == KindPaycheck
		}
		return a.Name < b.Name
	})
	return sum
}

// Dismiss marks the bill with id as "not a bill".
func (s *Service) Dismiss(ctx context.Context, id string) error {
	today := s.today()
	this, _ := reports.ParseMonth(today.Format("2006-01"))
	txns, err := s.history(ctx, this)
	if err != nil {
		return err
	}
	for _, ser := range recurring.Payments(txns, today) {
		if ID(ser.Key) == id {
			err := s.q.InsertRecurringDismissal(ctx, db.InsertRecurringDismissalParams{
				MerchantKey: ser.Key, Name: ser.Name, Now: database.FormatTimestamp(s.now()),
			})
			if err != nil {
				return fmt.Errorf("insert recurring dismissal: %w", err)
			}
			return nil
		}
	}
	return ErrNotFound
}

// Restore undoes Dismiss.
func (s *Service) Restore(ctx context.Context, id string) error {
	rows, err := s.q.ListRecurringDismissals(ctx)
	if err != nil {
		return fmt.Errorf("list recurring dismissals: %w", err)
	}
	for _, d := range rows {
		if ID(d.MerchantKey) == id {
			if _, err := s.q.DeleteRecurringDismissal(ctx, d.MerchantKey); err != nil {
				return fmt.Errorf("delete recurring dismissal: %w", err)
			}
			return nil
		}
	}
	return ErrNotFound
}
