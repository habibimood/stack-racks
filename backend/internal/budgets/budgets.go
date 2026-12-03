// Package budgets stores monthly spending budgets per expense category and
// compares them with actual spending.
//
// A category's recurring budget takes effect from a month and applies until it
// changes, so past months keep the budget they had; an override replaces it
// for one month. There is no rollover: each month stands alone. Spending is
// net of refunds and includes pending transactions (see package reports).
package budgets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

// MaxAmountCents caps a budget at $10 million, far above any real budget, so
// sums can never overflow.
const MaxAmountCents = 1_000_000_000

// sinceTheBeginning is the from_month of a recurring budget that also applies
// to every past month.
const sinceTheBeginning = "0000-01"

// HistoryMaxMonths caps the budget history request.
const HistoryMaxMonths = 24

// Scopes of a recurring budget change.
const (
	AppliesFromThisMonth = "this_month"
	AppliesFromAllMonths = "all_months"
)

// Alert levels for a category's spending against its budget.
const (
	AlertNone    = "none"
	AlertNear    = "near"    // at least the alert percent (a setting, default 80) spent
	AlertReached = "reached" // 100% or more
)

// Period statuses: where a month stands relative to today.
const (
	PeriodPast    = "past"
	PeriodCurrent = "current"
	PeriodFuture  = "future"
)

var ErrCategoryNotFound = errors.New("category not found")

// ValidationError is safe to show to the client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// CategoryBudget is one expense category's budget and spending for a month.
// Budget fields are nil when no budget is set.
type CategoryBudget struct {
	Category         transactions.Category
	DefaultCents     *int64 // recurring amount in effect this month
	OverrideCents    *int64 // this month only
	BudgetedCents    *int64 // override, else default
	SpentCents       int64  // net of refunds; may be negative
	RemainingCents   *int64 // budgeted - spent; negative when over
	ProjectedCents   int64  // month-end spending at the current pace
	Alert            string
	TransactionCount int
}

// Period says where a month stands relative to today.
type Period struct {
	Status      string
	DaysInMonth int
	DaysElapsed int // today included; all for a past month, 0 for a future one
}

// OverCategory is a budgeted category that went over budget.
type OverCategory struct {
	Category  transactions.Category
	OverCents int64 // spent - budgeted, positive
}

type Totals struct {
	BudgetedCents int64 // sum over categories with a budget
	// SpentCents is all spending in the month, in budgeted categories or not.
	SpentCents           int64
	SpentInBudgetedCents int64
	RemainingCents       int64 // budgeted - spent in budgeted categories
	// UnbudgetedSpendingCents is spending in categories without a budget,
	// uncategorized spending, and spending outside expense categories.
	UnbudgetedSpendingCents  int64
	ProjectedInBudgetedCents int64 // sum of ProjectedCents over budgeted categories
}

type MonthBudget struct {
	Month      reports.Month
	Period     Period
	Categories []CategoryBudget // every expense category, by name
	Totals     Totals
	TopOver    []OverCategory // up to 3, largest overspend first
	// AlertPercent is the setting that alerts were computed with.
	AlertPercent int64
}

// HistoryMonth is one month of budget vs. actual totals.
type HistoryMonth struct {
	Month                reports.Month
	BudgetedCents        int64
	SpentInBudgetedCents int64
	RemainingCents       int64
	OverCategoryCount    int
}

type Service struct {
	db      *sql.DB
	q       *db.Queries
	reports *reports.Service
	txns    *transactions.Service
	now     func() time.Time
}

func NewService(conn *sql.DB, txns *transactions.Service, rep *reports.Service) *Service {
	return &Service{db: conn, q: db.New(conn), reports: rep, txns: txns, now: time.Now}
}

// SetNow replaces the clock (tests).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

// Month returns budget vs. actual for every expense category.
func (s *Service) Month(ctx context.Context, month string) (MonthBudget, error) {
	m, err := reports.ParseMonth(month)
	if err != nil {
		return MonthBudget{}, err
	}
	cats, err := s.txns.Categories(ctx)
	if err != nil {
		return MonthBudget{}, err
	}
	defaults, err := s.q.ListBudgetDefaultsAsOf(ctx, m.String())
	if err != nil {
		return MonthBudget{}, fmt.Errorf("list budget defaults: %w", err)
	}
	overrides, err := s.q.ListBudgetOverrides(ctx, m.String())
	if err != nil {
		return MonthBudget{}, fmt.Errorf("list budget overrides: %w", err)
	}
	txns, err := s.reports.MonthTransactions(ctx, m)
	if err != nil {
		return MonthBudget{}, err
	}
	st, err := s.q.GetSettings(ctx)
	if err != nil {
		return MonthBudget{}, fmt.Errorf("get settings: %w", err)
	}
	return build(m, periodOf(m, s.now()), st.BudgetAlertPercent, cats, defaults, overrides, txns), nil
}

// History returns budget vs. actual totals for n months ending at month,
// oldest first.
func (s *Service) History(ctx context.Context, month string, n int) ([]HistoryMonth, error) {
	end, err := reports.ParseMonth(month)
	if err != nil {
		return nil, err
	}
	if n < 1 || n > HistoryMaxMonths {
		return nil, &ValidationError{"months", fmt.Sprintf("must be between 1 and %d", HistoryMaxMonths)}
	}
	out := make([]HistoryMonth, 0, n)
	for i := n - 1; i >= 0; i-- {
		b, err := s.Month(ctx, end.Add(-i).String())
		if err != nil {
			return nil, err
		}
		h := HistoryMonth{
			Month:                b.Month,
			BudgetedCents:        b.Totals.BudgetedCents,
			SpentInBudgetedCents: b.Totals.SpentInBudgetedCents,
			RemainingCents:       b.Totals.RemainingCents,
		}
		for _, c := range b.Categories {
			if c.RemainingCents != nil && *c.RemainingCents < 0 {
				h.OverCategoryCount++
			}
		}
		out = append(out, h)
	}
	return out, nil
}

// periodOf places month m relative to now's local date.
func periodOf(m reports.Month, now time.Time) Period {
	last, _ := time.Parse("2006-01-02", m.LastDay())
	p := Period{DaysInMonth: last.Day()}
	today := now.Format("2006-01")
	switch {
	case m.String() < today:
		p.Status, p.DaysElapsed = PeriodPast, p.DaysInMonth
	case m.String() > today:
		p.Status = PeriodFuture
	default:
		p.Status, p.DaysElapsed = PeriodCurrent, now.Day()
	}
	return p
}

// project estimates month-end spending from spending so far, at a straight
// pace. Past and future months return spent unchanged.
func project(spent int64, p Period) int64 {
	if p.Status != PeriodCurrent || p.DaysElapsed <= 0 {
		return spent
	}
	return spent * int64(p.DaysInMonth) / int64(p.DaysElapsed)
}

// alertFor is near at percent% of the budget and reached at 100% (any
// spending against a $0 budget).
func alertFor(budgeted *int64, spent, percent int64) string {
	switch {
	case budgeted == nil || spent <= 0:
		return AlertNone
	case spent >= *budgeted:
		return AlertReached
	case spent*100 >= *budgeted*percent:
		return AlertNear
	}
	return AlertNone
}

// build is the pure budget-vs-actual computation.
func build(m reports.Month, period Period, alertPercent int64, cats []transactions.Category, defaults []db.ListBudgetDefaultsAsOfRow,
	overrides []db.ListBudgetOverridesRow, txns []transactions.Transaction) MonthBudget {
	def := map[int64]int64{}
	for _, d := range defaults {
		def[d.CategoryID] = d.AmountCents
	}
	ovr := map[int64]int64{}
	for _, o := range overrides {
		ovr[o.CategoryID] = o.AmountCents
	}
	spent := map[int64]reports.CategoryTotal{}
	for _, c := range reports.SpendingByCategory(txns) {
		if c.Category != nil {
			spent[c.Category.ID] = c
		}
	}

	out := MonthBudget{Month: m, Period: period, AlertPercent: alertPercent}
	out.Totals.SpentCents = reports.Summarize(txns).SpendingCents
	for _, c := range cats {
		if c.Kind != transfers.KindExpense {
			continue
		}
		cb := CategoryBudget{Category: c}
		if st, ok := spent[c.ID]; ok {
			cb.SpentCents, cb.TransactionCount = st.AmountCents, st.TransactionCount
		}
		if v, ok := def[c.ID]; ok {
			cb.DefaultCents = ptr(v)
			cb.BudgetedCents = ptr(v)
		}
		if v, ok := ovr[c.ID]; ok {
			cb.OverrideCents = ptr(v)
			cb.BudgetedCents = ptr(v)
		}
		cb.ProjectedCents = project(cb.SpentCents, period)
		cb.Alert = alertFor(cb.BudgetedCents, cb.SpentCents, alertPercent)
		if cb.BudgetedCents != nil {
			cb.RemainingCents = ptr(*cb.BudgetedCents - cb.SpentCents)
			out.Totals.BudgetedCents += *cb.BudgetedCents
			out.Totals.SpentInBudgetedCents += cb.SpentCents
			out.Totals.ProjectedInBudgetedCents += cb.ProjectedCents
			if *cb.RemainingCents < 0 {
				out.TopOver = append(out.TopOver, OverCategory{Category: c, OverCents: -*cb.RemainingCents})
			}
		}
		out.Categories = append(out.Categories, cb)
	}
	sortByBudget(out.Categories)
	sort.SliceStable(out.TopOver, func(i, j int) bool { return out.TopOver[i].OverCents > out.TopOver[j].OverCents })
	if len(out.TopOver) > 3 {
		out.TopOver = out.TopOver[:3]
	}
	out.Totals.RemainingCents = out.Totals.BudgetedCents - out.Totals.SpentInBudgetedCents
	out.Totals.UnbudgetedSpendingCents = out.Totals.SpentCents - out.Totals.SpentInBudgetedCents
	return out
}

func ptr(v int64) *int64 { return &v }

// SetDefault sets the recurring monthly budget for an expense category.
//
// With AppliesFromThisMonth (or ""), it takes effect from the current month and
// past months keep the budget they had, except that a category's first
// recurring budget also applies to past months. AppliesFromAllMonths replaces
// the budget for every month.
func (s *Service) SetDefault(ctx context.Context, categoryID, amountCents int64, appliesFrom string) error {
	if appliesFrom == "" {
		appliesFrom = AppliesFromThisMonth
	}
	if appliesFrom != AppliesFromThisMonth && appliesFrom != AppliesFromAllMonths {
		return &ValidationError{"applies_from", "must be this_month or all_months"}
	}
	if err := s.checkBudgetable(ctx, categoryID, amountCents); err != nil {
		return err
	}
	now := s.now()
	return s.inTx(ctx, func(q *db.Queries) error {
		return setDefault(ctx, q, categoryID, amountCents, appliesFrom, now)
	})
}

// setDefault is SetDefault's write, through q (which may be in a transaction).
func setDefault(ctx context.Context, q *db.Queries, categoryID, amountCents int64, appliesFrom string, now time.Time) error {
	from := now.Format("2006-01")
	if appliesFrom == AppliesFromAllMonths {
		if err := q.DeleteBudgetDefaultHistory(ctx, categoryID); err != nil {
			return err
		}
		from = sinceTheBeginning
	} else {
		n, err := q.CountBudgetDefaultHistory(ctx, categoryID)
		if err != nil {
			return err
		}
		if n == 0 {
			from = sinceTheBeginning
		} else if err := q.DeleteBudgetDefaultsFrom(ctx, db.DeleteBudgetDefaultsFromParams{
			CategoryID: categoryID, FromMonth: from,
		}); err != nil {
			return err
		}
	}
	return q.UpsertBudgetDefaultFrom(ctx, db.UpsertBudgetDefaultFromParams{
		CategoryID:  categoryID,
		FromMonth:   from,
		AmountCents: sql.NullInt64{Int64: amountCents, Valid: true},
		Now:         database.FormatTimestamp(now),
	})
}

// ClearDefault removes the recurring budget from the current month on. Past
// months keep theirs; overrides are kept.
func (s *Service) ClearDefault(ctx context.Context, categoryID int64) error {
	if _, err := s.category(ctx, categoryID); err != nil {
		return err
	}
	now := s.now()
	return s.inTx(ctx, func(q *db.Queries) error {
		return clearDefault(ctx, q, categoryID, AppliesFromThisMonth, now)
	})
}

// clearDefault removes a recurring budget from the current month on, or, with
// AppliesFromAllMonths, from every month.
func clearDefault(ctx context.Context, q *db.Queries, categoryID int64, appliesFrom string, now time.Time) error {
	if appliesFrom == AppliesFromAllMonths {
		return q.DeleteBudgetDefaultHistory(ctx, categoryID)
	}
	from := now.Format("2006-01")
	if err := q.DeleteBudgetDefaultsFrom(ctx, db.DeleteBudgetDefaultsFromParams{
		CategoryID: categoryID, FromMonth: from,
	}); err != nil {
		return err
	}
	// Nothing left before this month means there is nothing to end.
	n, err := q.CountBudgetDefaultHistory(ctx, categoryID)
	if err != nil || n == 0 {
		return err
	}
	return q.UpsertBudgetDefaultFrom(ctx, db.UpsertBudgetDefaultFromParams{
		CategoryID: categoryID, FromMonth: from, Now: database.FormatTimestamp(now),
	})
}

func (s *Service) inTx(ctx context.Context, fn func(*db.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return fmt.Errorf("budget default: %w", err)
	}
	return tx.Commit()
}

// SetOverride sets the budget for one month, replacing the default.
func (s *Service) SetOverride(ctx context.Context, categoryID int64, month string, amountCents int64) error {
	m, err := reports.ParseMonth(month)
	if err != nil {
		return err
	}
	if err := s.checkBudgetable(ctx, categoryID, amountCents); err != nil {
		return err
	}
	return s.q.UpsertBudgetOverride(ctx, db.UpsertBudgetOverrideParams{
		CategoryID: categoryID, Month: m.String(), AmountCents: amountCents, Now: database.FormatTimestamp(s.now()),
	})
}

// ClearOverride removes a month's override; the default applies again.
func (s *Service) ClearOverride(ctx context.Context, categoryID int64, month string) error {
	m, err := reports.ParseMonth(month)
	if err != nil {
		return err
	}
	if _, err := s.category(ctx, categoryID); err != nil {
		return err
	}
	_, err = s.q.DeleteBudgetOverride(ctx, db.DeleteBudgetOverrideParams{CategoryID: categoryID, Month: m.String()})
	return err
}

func (s *Service) checkBudgetable(ctx context.Context, categoryID, amountCents int64) error {
	c, err := s.category(ctx, categoryID)
	if err != nil {
		return err
	}
	if c.Kind != transfers.KindExpense {
		return &ValidationError{"category", "only expense categories can have a budget"}
	}
	if amountCents < 0 || amountCents > MaxAmountCents {
		return &ValidationError{"amount_cents", fmt.Sprintf("must be between 0 and %d", int64(MaxAmountCents))}
	}
	return nil
}

func (s *Service) category(ctx context.Context, id int64) (db.Category, error) {
	c, err := s.q.GetCategory(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Category{}, ErrCategoryNotFound
	}
	if err != nil {
		return db.Category{}, fmt.Errorf("get category: %w", err)
	}
	return c, nil
}

// sortByBudget orders categories by budget, largest first; categories without
// a budget come last. Ties go by name.
func sortByBudget(cs []CategoryBudget) {
	budget := func(c CategoryBudget) int64 {
		if c.BudgetedCents == nil {
			return -1
		}
		return *c.BudgetedCents
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if bi, bj := budget(cs[i]), budget(cs[j]); bi != bj {
			return bi > bj
		}
		return strings.ToLower(cs[i].Category.Name) < strings.ToLower(cs[j].Category.Name)
	})
}
