// Package budgets stores monthly spending budgets per expense category and
// compares them with actual spending.
//
// A category's recurring default applies to every month; an override replaces
// it for one month. There is no rollover: each month stands alone. Spending is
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
	DefaultCents     *int64 // recurring amount
	OverrideCents    *int64 // this month only
	BudgetedCents    *int64 // override, else default
	SpentCents       int64  // net of refunds; may be negative
	RemainingCents   *int64 // budgeted - spent; negative when over
	TransactionCount int
}

type Totals struct {
	BudgetedCents int64 // sum over categories with a budget
	// SpentCents is all spending in the month, in budgeted categories or not.
	SpentCents           int64
	SpentInBudgetedCents int64
	RemainingCents       int64 // budgeted - spent in budgeted categories
	// UnbudgetedSpendingCents is spending in categories without a budget,
	// uncategorized spending, and spending outside expense categories.
	UnbudgetedSpendingCents int64
}

type MonthBudget struct {
	Month      reports.Month
	Categories []CategoryBudget // every expense category, by name
	Totals     Totals
}

type Service struct {
	q       *db.Queries
	reports *reports.Service
	txns    *transactions.Service
	now     func() time.Time
}

func NewService(conn *sql.DB, txns *transactions.Service, rep *reports.Service) *Service {
	return &Service{q: db.New(conn), reports: rep, txns: txns, now: time.Now}
}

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
	defaults, err := s.q.ListBudgetDefaults(ctx)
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
	return build(m, cats, defaults, overrides, txns), nil
}

// build is the pure budget-vs-actual computation.
func build(m reports.Month, cats []transactions.Category, defaults []db.ListBudgetDefaultsRow,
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

	out := MonthBudget{Month: m}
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
		if cb.BudgetedCents != nil {
			cb.RemainingCents = ptr(*cb.BudgetedCents - cb.SpentCents)
			out.Totals.BudgetedCents += *cb.BudgetedCents
			out.Totals.SpentInBudgetedCents += cb.SpentCents
		}
		out.Categories = append(out.Categories, cb)
	}
	sort.SliceStable(out.Categories, func(i, j int) bool {
		return strings.ToLower(out.Categories[i].Category.Name) < strings.ToLower(out.Categories[j].Category.Name)
	})
	out.Totals.RemainingCents = out.Totals.BudgetedCents - out.Totals.SpentInBudgetedCents
	out.Totals.UnbudgetedSpendingCents = out.Totals.SpentCents - out.Totals.SpentInBudgetedCents
	return out
}

func ptr(v int64) *int64 { return &v }

// SetDefault sets the recurring monthly budget for an expense category.
func (s *Service) SetDefault(ctx context.Context, categoryID, amountCents int64) error {
	if err := s.checkBudgetable(ctx, categoryID, amountCents); err != nil {
		return err
	}
	return s.q.UpsertBudgetDefault(ctx, db.UpsertBudgetDefaultParams{
		CategoryID: categoryID, AmountCents: amountCents, Now: database.FormatTimestamp(s.now()),
	})
}

// ClearDefault removes the recurring budget. Overrides are kept.
func (s *Service) ClearDefault(ctx context.Context, categoryID int64) error {
	if _, err := s.category(ctx, categoryID); err != nil {
		return err
	}
	_, err := s.q.DeleteBudgetDefault(ctx, categoryID)
	return err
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
