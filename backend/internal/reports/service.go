package reports

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

const (
	DefaultTrendMonths = 6
	MaxTrendMonths     = 24
	TopMerchantCount   = 10
	monthLayout        = "2006-01"
)

var ErrAccountNotFound = errors.New("account not found")

// ValidationError is safe to show to the client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// Month is a calendar month, e.g. 2026-11.
type Month struct{ t time.Time }

// ParseMonth parses YYYY-MM.
func ParseMonth(s string) (Month, error) {
	t, err := time.Parse(monthLayout, s)
	if err != nil || t.Format(monthLayout) != s {
		return Month{}, &ValidationError{"month", "must be a month in YYYY-MM format"}
	}
	return Month{t}, nil
}

func (m Month) String() string   { return m.t.Format(monthLayout) }
func (m Month) FirstDay() string { return m.t.Format("2006-01-02") }
func (m Month) LastDay() string  { return m.t.AddDate(0, 1, -1).Format("2006-01-02") }
func (m Month) Add(n int) Month  { return Month{m.t.AddDate(0, n, 0)} }

// Contains reports whether date (YYYY-MM-DD) is in the month.
func (m Month) Contains(date string) bool {
	return len(date) >= 7 && date[:7] == m.String()
}

type AccountTotalNamed struct {
	AccountTotal
	Name  string
	Type  string
	Color string
}

type TrendPoint struct {
	Month Month
	Totals
}

type Monthly struct {
	Month            Month
	AccountID        *int64
	Totals           Totals
	SpendingCategory []CategoryTotal
	IncomeCategory   []CategoryTotal
	Accounts         []AccountTotalNamed
	TopMerchants     []MerchantTotal
	Trend            []TrendPoint // oldest first, ending at Month
}

type Service struct {
	txns *transactions.Service
	q    *db.Queries
}

func NewService(conn *sql.DB, txns *transactions.Service) *Service {
	return &Service{txns: txns, q: db.New(conn)}
}

// MonthTransactions returns the month's transactions with their flows,
// ready for adding up (transactions.Service.Counted).
func (s *Service) MonthTransactions(ctx context.Context, m Month) ([]transactions.Transaction, error) {
	return s.txns.Counted(ctx, m.FirstDay(), m.LastDay())
}

// Monthly builds the report for month, optionally for one account, with a
// trend over the trendMonths months ending at month (0 = default).
func (s *Service) Monthly(ctx context.Context, month string, accountID *int64, trendMonths int) (Monthly, error) {
	m, err := ParseMonth(month)
	if err != nil {
		return Monthly{}, err
	}
	switch {
	case trendMonths == 0:
		trendMonths = DefaultTrendMonths
	case trendMonths < 1 || trendMonths > MaxTrendMonths:
		return Monthly{}, &ValidationError{"months", fmt.Sprintf("must be between 1 and %d", MaxTrendMonths)}
	}

	accts, err := s.q.ListAllAccounts(ctx)
	if err != nil {
		return Monthly{}, fmt.Errorf("list accounts: %w", err)
	}
	type acctInfo struct{ name, typ, color string }
	info := make(map[int64]acctInfo, len(accts))
	for _, a := range accts {
		info[a.ID] = acctInfo{a.Name, a.Type, accounts.ColorOf(a.ID, a.Color)}
	}
	if accountID != nil {
		if _, ok := info[*accountID]; !ok {
			return Monthly{}, ErrAccountNotFound
		}
	}

	first := m.Add(-(trendMonths - 1))
	all, err := s.txns.Counted(ctx, first.FirstDay(), m.LastDay())
	if err != nil {
		return Monthly{}, err
	}
	if accountID != nil {
		filtered := all[:0]
		for _, x := range all {
			if x.AccountID == *accountID {
				filtered = append(filtered, x)
			}
		}
		all = filtered
	}

	out := Monthly{Month: m, AccountID: accountID}
	var current []transactions.Transaction
	for i := 0; i < trendMonths; i++ {
		tm := first.Add(i)
		var in []transactions.Transaction
		for _, x := range all {
			if tm.Contains(x.Date) {
				in = append(in, x)
			}
		}
		out.Trend = append(out.Trend, TrendPoint{Month: tm, Totals: Summarize(in)})
		if i == trendMonths-1 {
			current = in
		}
	}

	out.Totals = Summarize(current)
	out.SpendingCategory = SpendingByCategory(current)
	out.IncomeCategory = IncomeByCategory(current)
	out.TopMerchants = TopMerchants(current, TopMerchantCount)
	for _, a := range ByAccount(current) {
		out.Accounts = append(out.Accounts, AccountTotalNamed{AccountTotal: a, Name: info[a.AccountID].name, Type: info[a.AccountID].typ, Color: info[a.AccountID].color})
	}
	return out, nil
}

// CategoryDetail is the transactions behind one category total of a monthly
// report, newest first. TotalCents matches that total (positive cents).
type CategoryDetail struct {
	Month        Month
	Flow         string
	TotalCents   int64
	Transactions []transactions.Transaction
}

// CategoryTransactions returns the month's transactions that make up one
// entry of spending_by_category (flow "spending") or income_by_category (flow
// "income"). categoryID nil selects transactions without a category.
func (s *Service) CategoryTransactions(ctx context.Context, month, flow string, categoryID *int64) (CategoryDetail, error) {
	m, err := ParseMonth(month)
	if err != nil {
		return CategoryDetail{}, err
	}
	var sign int64
	switch flow {
	case transfers.FlowSpending:
		sign = -1
	case transfers.FlowIncome:
		sign = 1
	default:
		return CategoryDetail{}, &ValidationError{"flow", "must be spending or income"}
	}
	all, err := s.MonthTransactions(ctx, m)
	if err != nil {
		return CategoryDetail{}, err
	}
	out := CategoryDetail{Month: m, Flow: flow, Transactions: []transactions.Transaction{}}
	for _, x := range all {
		if x.Flow != flow {
			continue
		}
		if categoryID == nil && x.Category != nil ||
			categoryID != nil && (x.Category == nil || x.Category.ID != *categoryID) {
			continue
		}
		out.TotalCents += sign * x.CountedCents()
		out.Transactions = append(out.Transactions, x)
	}
	// Range is oldest first; show newest first like the transaction list.
	sort.SliceStable(out.Transactions, func(i, j int) bool {
		a, b := out.Transactions[i], out.Transactions[j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		return a.ID > b.ID
	})
	return out, nil
}
