// Package insights explains a month's spending: the biggest categories and how
// they changed from the month before, budgets that keep being overspent, and
// the savings rate over time.
//
// Totals come from package reports (net savings = income - spending; transfers
// between linked accounts and money received from people are not income) and
// budgets from package budgets, so the numbers match those pages to the cent.
package insights

import (
	"context"
	"fmt"
	"sort"
	"time"

	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

const (
	TopCategoryCount = 5
	// MinStreak is how many full months in a row a category must be over budget.
	MinStreak = 3
	// MaxStreakMonths bounds how far back a streak is followed.
	MaxStreakMonths = 24
	TrendMonths     = 12
)

// ValidationError is safe to show to the client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// CategoryChange is one category's spending this month against last month's.
// For the current month both sides cover the same days (see Insights.ThroughDay).
type CategoryChange struct {
	Category      *transactions.Category // nil = uncategorized
	AmountCents   int64
	PreviousCents int64
	ChangeCents   int64  // amount - previous
	ChangePercent *int64 // rounded; nil when last month had no spending to compare with
}

// Overspend is a budgeted category over budget in each of the StreakMonths
// full months ending at Insights.StreakThrough.
type Overspend struct {
	Category         transactions.Category
	StreakMonths     int
	Since            reports.Month // first month of the streak
	OverCents        int64         // total over budget across the streak
	AverageOverCents int64         // OverCents / StreakMonths, rounded down
	BudgetedCents    int64         // the budget in the streak's latest month
	SpentCents       int64         // spending in the streak's latest month
}

// SavingsPoint is income, spending, and what was left for a span of time.
type SavingsPoint struct {
	IncomeCents   int64
	SpendingCents int64
	SavedCents    int64  // income - spending; negative when spending was higher
	RateBP        *int64 // saved / income in basis points (2345 = 23.45%); nil without income
}

type MonthSavings struct {
	Month reports.Month
	SavingsPoint
}

type Savings struct {
	Month      SavingsPoint
	Trend      []MonthSavings // TrendMonths months, oldest first, ending at the month
	YearToDate SavingsPoint   // January through the month
	AllTime    SavingsPoint   // everything up to the end of the month
	Since      string         // date of the first transaction counted in AllTime; "" when none
}

type Insights struct {
	Month reports.Month
	Today string
	// ThroughDay is set for the current month: both it and the previous month
	// are compared over days 1..ThroughDay (capped at the previous month's length).
	ThroughDay    int
	TopCategories []CategoryChange
	// StreakThrough is the latest full month: the month itself, or the one
	// before it when the month is still running.
	StreakThrough reports.Month
	Overspending  []Overspend // longest streak first
	Savings       Savings
}

type Service struct {
	txns    *transactions.Service
	budgets *budgets.Service
	now     func() time.Time
}

func NewService(txns *transactions.Service, b *budgets.Service) *Service {
	return &Service{txns: txns, budgets: b, now: time.Now}
}

// SetNow replaces the clock (tests).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

// Get returns the insights for month (YYYY-MM; "" = this month). Future months
// are rejected.
func (s *Service) Get(ctx context.Context, month string) (Insights, error) {
	now := s.now()
	current, _ := reports.ParseMonth(now.Format("2006-01"))
	m := current
	if month != "" {
		var err error
		if m, err = reports.ParseMonth(month); err != nil {
			return Insights{}, &ValidationError{"month", "must be a month in YYYY-MM format"}
		}
	}
	if m.String() > current.String() {
		return Insights{}, &ValidationError{"month", "must not be in the future"}
	}

	all, err := s.txns.Counted(ctx, "0001-01-01", m.LastDay())
	if err != nil {
		return Insights{}, err
	}
	out := summarize(m, now, all)

	ref := m
	if m == current {
		ref = m.Add(-1)
	}
	out.StreakThrough = ref
	var months []budgets.MonthBudget // newest first
	for i := 0; i < MaxStreakMonths; i++ {
		b, err := s.budgets.Month(ctx, ref.Add(-i).String())
		if err != nil {
			return Insights{}, fmt.Errorf("budget month: %w", err)
		}
		months = append(months, b)
		if !anyOver(b, months) {
			break
		}
	}
	out.Overspending = overspending(months)
	return out, nil
}

// anyOver reports whether some category is still on a streak through every
// month loaded so far, so loading an older month could lengthen it.
func anyOver(latest budgets.MonthBudget, months []budgets.MonthBudget) bool {
	for _, c := range latest.Categories {
		if over(c) && onStreak(c.Category.ID, months) {
			return true
		}
	}
	return false
}

func onStreak(id int64, months []budgets.MonthBudget) bool {
	for _, m := range months {
		c, ok := find(m, id)
		if !ok || !over(c) {
			return false
		}
	}
	return true
}

func find(m budgets.MonthBudget, id int64) (budgets.CategoryBudget, bool) {
	for _, c := range m.Categories {
		if c.Category.ID == id {
			return c, true
		}
	}
	return budgets.CategoryBudget{}, false
}

func over(c budgets.CategoryBudget) bool {
	return c.BudgetedCents != nil && c.SpentCents > *c.BudgetedCents
}

// overspending finds the categories over budget in at least MinStreak months
// in a row, counting back from months[0] (months are newest first).
func overspending(months []budgets.MonthBudget) []Overspend {
	out := []Overspend{}
	if len(months) == 0 {
		return out
	}
	for _, c := range months[0].Categories {
		if !over(c) {
			continue
		}
		o := Overspend{Category: c.Category, BudgetedCents: *c.BudgetedCents, SpentCents: c.SpentCents}
		for _, m := range months {
			mc, ok := find(m, c.Category.ID)
			if !ok || !over(mc) {
				break
			}
			o.StreakMonths++
			o.Since = m.Month
			o.OverCents += mc.SpentCents - *mc.BudgetedCents
		}
		if o.StreakMonths >= MinStreak {
			o.AverageOverCents = o.OverCents / int64(o.StreakMonths)
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].StreakMonths != out[j].StreakMonths {
			return out[i].StreakMonths > out[j].StreakMonths
		}
		return out[i].OverCents > out[j].OverCents
	})
	return out
}

// summarize computes the top categories and savings for month m from every
// transaction up to the end of m (oldest first).
func summarize(m reports.Month, now time.Time, all []transactions.Transaction) Insights {
	out := Insights{Month: m, Today: now.Format("2006-01-02")}

	prev := m.Add(-1)
	curTo, prevTo := m.LastDay(), prev.LastDay()
	if m.String() == now.Format("2006-01") {
		out.ThroughDay = now.Day()
		curTo = out.Today
		if d := now.Day(); d < days(prev) {
			prevTo = fmt.Sprintf("%s-%02d", prev, d)
		}
	}
	var cur, before []transactions.Transaction
	for _, x := range all {
		switch {
		case m.Contains(x.Date) && x.Date <= curTo:
			cur = append(cur, x)
		case prev.Contains(x.Date) && x.Date <= prevTo:
			before = append(before, x)
		}
	}
	out.TopCategories = topCategories(cur, before)

	// Savings over whole months (the current one so far).
	first := m.Add(-(TrendMonths - 1))
	byMonth := map[string][]transactions.Transaction{}
	var ytd, life []transactions.Transaction
	jan := m.String()[:4] + "-01"
	for _, x := range all {
		k := x.Date[:7]
		if k >= first.String() {
			byMonth[k] = append(byMonth[k], x)
		}
		if k >= jan {
			ytd = append(ytd, x)
		}
		life = append(life, x)
		if out.Savings.Since == "" && (x.Flow == transfers.FlowSpending || x.Flow == transfers.FlowIncome) {
			out.Savings.Since = x.Date
		}
	}
	for i := 0; i < TrendMonths; i++ {
		tm := first.Add(i)
		out.Savings.Trend = append(out.Savings.Trend, MonthSavings{Month: tm, SavingsPoint: point(byMonth[tm.String()])})
	}
	out.Savings.Month = out.Savings.Trend[TrendMonths-1].SavingsPoint
	out.Savings.YearToDate = point(ytd)
	out.Savings.AllTime = point(life)
	return out
}

func days(m reports.Month) int {
	t, _ := time.Parse("2006-01-02", m.LastDay())
	return t.Day()
}

func topCategories(cur, before []transactions.Transaction) []CategoryChange {
	prev := map[int64]int64{}
	for _, c := range reports.SpendingByCategory(before) {
		prev[categoryID(c.Category)] = c.AmountCents
	}
	out := []CategoryChange{}
	for _, c := range reports.SpendingByCategory(cur) {
		if len(out) == TopCategoryCount || c.AmountCents <= 0 {
			break
		}
		p := prev[categoryID(c.Category)]
		cc := CategoryChange{Category: c.Category, AmountCents: c.AmountCents, PreviousCents: p, ChangeCents: c.AmountCents - p}
		if p > 0 {
			v := roundDiv(cc.ChangeCents*100, p)
			cc.ChangePercent = &v
		}
		out = append(out, cc)
	}
	return out
}

func categoryID(c *transactions.Category) int64 {
	if c == nil {
		return 0
	}
	return c.ID
}

func point(txns []transactions.Transaction) SavingsPoint {
	t := reports.Summarize(txns)
	p := SavingsPoint{IncomeCents: t.IncomeCents, SpendingCents: t.SpendingCents, SavedCents: t.NetSavingsCents()}
	if t.IncomeCents > 0 {
		v := roundDiv(p.SavedCents*10000, t.IncomeCents)
		p.RateBP = &v
	}
	return p
}

// roundDiv divides, rounding half away from zero. d must be positive.
func roundDiv(n, d int64) int64 {
	if n < 0 {
		return -((-n + d/2) / d)
	}
	return (n + d/2) / d
}
