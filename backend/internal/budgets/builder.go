package budgets

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/recurring"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

// Budget builder templates. Percent templates set a target share of income
// for each budget group; zero-based gives every dollar of income a job.
const (
	Template503020    = "50_30_20"
	Template702010    = "70_20_10"
	TemplateZeroBased = "zero_based"
	TemplateNone      = "none"
)

// templateShares are the percent templates' shares of income for needs, wants,
// and savings.
var templateShares = map[string]GroupAmounts{
	Template503020: {NeedsCents: 50, WantsCents: 30, SavingsCents: 20},
	Template702010: {NeedsCents: 70, WantsCents: 20, SavingsCents: 10},
}

// BuilderHistoryMonths is how many full months the builder's averages and
// recurring deposits look back.
const BuilderHistoryMonths = 6

// GroupAmounts is an amount per budget group.
type GroupAmounts struct {
	NeedsCents   int64
	WantsCents   int64
	SavingsCents int64
}

func (g *GroupAmounts) add(group string, cents int64) {
	switch group {
	case transactions.BudgetGroupNeeds:
		g.NeedsCents += cents
	case transactions.BudgetGroupSavings:
		g.SavingsCents += cents
	default:
		g.WantsCents += cents
	}
}

func (g GroupAmounts) of(group string) int64 {
	switch group {
	case transactions.BudgetGroupNeeds:
		return g.NeedsCents
	case transactions.BudgetGroupSavings:
		return g.SavingsCents
	}
	return g.WantsCents
}

// BuilderIncome is what the builder suggests for monthly income.
type BuilderIncome struct {
	// PlannedCents is the income saved with the last plan, if any.
	PlannedCents   *int64
	LastMonthCents int64
	Average3Cents  int64
	Average6Cents  int64
	// RecurringDeposits are income deposits that repeat and are still coming.
	RecurringDeposits []recurring.Series
	// RecurringMonthlyCents is their combined monthly amount.
	RecurringMonthlyCents int64
}

// BuilderCategory is one expense category's history and suggestion.
type BuilderCategory struct {
	Category transactions.Category
	// CurrentBudgetCents is the budget in effect this month, if any.
	CurrentBudgetCents *int64
	LastMonthCents     int64
	Average3Cents      int64
	Average6Cents      int64
	// TransactionCount covers the history months.
	TransactionCount int
	// SuggestedCents is the plan's amount; nil means no suggestion.
	SuggestedCents *int64
}

// Builder is everything the budget builder page needs.
type Builder struct {
	// Month is the current month: saved budgets take effect from it.
	Month reports.Month
	// HistoryMonths is how many full months the averages cover (up to
	// BuilderHistoryMonths; fewer when the data starts later).
	HistoryMonths int
	Income        BuilderIncome
	// SavedTemplate is the template saved with the last plan, if any.
	SavedTemplate *string
	// Template and IncomeCents are what the suggestions were made for.
	Template    string
	IncomeCents int64
	// Targets are the percent template's group targets; nil otherwise.
	Targets    *GroupAmounts
	Categories []BuilderCategory // expense categories, by name
}

// Builder returns history and suggestions for building a budget. template is
// one of the Template* constants ("" = the saved one, else none). incomeCents
// is the income to plan with (nil = the saved one, else the recurring
// deposits, else the 3-month average).
func (s *Service) Builder(ctx context.Context, template string, incomeCents *int64) (Builder, error) {
	st, err := s.q.GetSettings(ctx)
	if err != nil {
		return Builder{}, fmt.Errorf("get settings: %w", err)
	}
	if template == "" {
		template = TemplateNone
		if st.BudgetTemplate.Valid {
			template = st.BudgetTemplate.String
		}
	}
	if err := validTemplate(template); err != nil {
		return Builder{}, err
	}
	if incomeCents != nil && (*incomeCents < 0 || *incomeCents > MaxAmountCents) {
		return Builder{}, &ValidationError{"income_cents", fmt.Sprintf("must be between 0 and %d", int64(MaxAmountCents))}
	}

	now := s.now()
	month, _ := reports.ParseMonth(now.Format("2006-01"))
	current, err := s.Month(ctx, month.String())
	if err != nil {
		return Builder{}, err
	}
	first := month.Add(-BuilderHistoryMonths)
	all, err := s.txns.Counted(ctx, first.FirstDay(), month.LastDay())
	if err != nil {
		return Builder{}, err
	}
	firstDate, err := s.q.FirstTransactionDate(ctx)
	if err != nil {
		return Builder{}, fmt.Errorf("first transaction date: %w", err)
	}

	b := buildBuilder(month, firstDate, current, all, now)
	if st.PlannedIncomeCents.Valid {
		b.Income.PlannedCents = ptr(st.PlannedIncomeCents.Int64)
	}
	if st.BudgetTemplate.Valid {
		t := st.BudgetTemplate.String
		b.SavedTemplate = &t
	}
	switch {
	case incomeCents != nil:
		b.IncomeCents = *incomeCents
	case b.Income.PlannedCents != nil:
		b.IncomeCents = *b.Income.PlannedCents
	case b.Income.RecurringMonthlyCents > 0:
		b.IncomeCents = b.Income.RecurringMonthlyCents
	default:
		b.IncomeCents = b.Income.Average3Cents
	}
	suggest(&b, template)
	return b, nil
}

func validTemplate(t string) error {
	switch t {
	case Template503020, Template702010, TemplateZeroBased, TemplateNone:
		return nil
	}
	return &ValidationError{"template", "must be 50_30_20, 70_20_10, zero_based, or none"}
}

// buildBuilder is the pure part: history per category and income, from the
// transactions dated from BuilderHistoryMonths months before month through
// the end of month. firstDate is the earliest transaction's date ("" if none).
func buildBuilder(month reports.Month, firstDate string, current MonthBudget, txns []transactions.Transaction, now time.Time) Builder {
	b := Builder{Month: month}

	// Full months of history the data covers, newest first: month-1, month-2...
	start := month.Add(-BuilderHistoryMonths)
	if len(firstDate) >= 7 && firstDate[:7] > start.String() {
		if m, err := reports.ParseMonth(firstDate[:7]); err == nil {
			start = m
		}
	}
	var months []reports.Month
	for m := month.Add(-1); m.String() >= start.String() && len(months) < BuilderHistoryMonths; m = m.Add(-1) {
		months = append(months, m)
	}
	if firstDate == "" {
		months = nil
	}
	b.HistoryMonths = len(months)

	byMonth := map[string][]transactions.Transaction{}
	for _, t := range txns {
		if len(t.Date) >= 7 {
			byMonth[t.Date[:7]] = append(byMonth[t.Date[:7]], t)
		}
	}
	// spent[i][category] and income[i] for months[i].
	spent := make([]map[int64]reports.CategoryTotal, len(months))
	income := make([]int64, len(months))
	for i, m := range months {
		spent[i] = map[int64]reports.CategoryTotal{}
		for _, c := range reports.SpendingByCategory(byMonth[m.String()]) {
			if c.Category != nil {
				spent[i][c.Category.ID] = c
			}
		}
		income[i] = reports.Summarize(byMonth[m.String()]).IncomeCents
	}
	avg := func(f func(i int) int64, n int) int64 {
		n = min(n, len(months))
		if n == 0 {
			return 0
		}
		var sum int64
		for i := 0; i < n; i++ {
			sum += f(i)
		}
		return roundDiv(sum, int64(n))
	}

	b.Income.Average3Cents = avg(func(i int) int64 { return income[i] }, 3)
	b.Income.Average6Cents = avg(func(i int) int64 { return income[i] }, 6)
	if len(months) > 0 {
		b.Income.LastMonthCents = income[0]
	}
	b.Income.RecurringDeposits = recurring.Detect(txns, transfers.FlowIncome, true, now)
	for _, d := range b.Income.RecurringDeposits {
		b.Income.RecurringMonthlyCents += d.MonthlyCents
	}

	for _, cb := range current.Categories {
		id := cb.Category.ID
		bc := BuilderCategory{Category: cb.Category, CurrentBudgetCents: cb.BudgetedCents}
		amount := func(i int) int64 { return spent[i][id].AmountCents }
		bc.Average3Cents = avg(amount, 3)
		bc.Average6Cents = avg(amount, 6)
		if len(months) > 0 {
			bc.LastMonthCents = amount(0)
		}
		for i := range months {
			bc.TransactionCount += spent[i][id].TransactionCount
		}
		b.Categories = append(b.Categories, bc)
	}
	sort.SliceStable(b.Categories, func(i, j int) bool {
		return strings.ToLower(b.Categories[i].Category.Name) < strings.ToLower(b.Categories[j].Category.Name)
	})
	return b
}

// suggest fills each category's SuggestedCents for template and b.IncomeCents.
//
//   - none: the current budget.
//   - zero_based: the 6-month average, rounded up to whole dollars, for
//     categories with spending; else the current budget.
//   - percent templates: each group's target (its share of income) split
//     across the group's categories in proportion to their 6-month averages,
//     in whole dollars. A group without any spending history gets no
//     suggestions; the owner types them.
func suggest(b *Builder, template string) {
	b.Template, b.Targets = template, nil
	for i := range b.Categories {
		b.Categories[i].SuggestedCents = nil
	}
	switch template {
	case TemplateNone:
		for i := range b.Categories {
			b.Categories[i].SuggestedCents = b.Categories[i].CurrentBudgetCents
		}
	case TemplateZeroBased:
		for i := range b.Categories {
			c := &b.Categories[i]
			if c.Average6Cents > 0 {
				c.SuggestedCents = ptr(ceilDollars(c.Average6Cents))
			} else {
				c.SuggestedCents = c.CurrentBudgetCents
			}
		}
	default:
		shares := templateShares[template]
		t := GroupAmounts{
			NeedsCents:   b.IncomeCents * shares.NeedsCents / 100,
			WantsCents:   b.IncomeCents * shares.WantsCents / 100,
			SavingsCents: b.IncomeCents * shares.SavingsCents / 100,
		}
		b.Targets = &t
		for _, g := range []string{transactions.BudgetGroupNeeds, transactions.BudgetGroupWants, transactions.BudgetGroupSavings} {
			var idx []int
			var weights []int64
			for i, c := range b.Categories {
				if c.Category.BudgetGroup == g {
					idx = append(idx, i)
					weights = append(weights, max(c.Average6Cents, 0))
				}
			}
			dollars := splitDollars(t.of(g)/100, weights)
			if dollars == nil {
				continue
			}
			for k, i := range idx {
				if weights[k] > 0 {
					b.Categories[i].SuggestedCents = ptr(dollars[k] * 100)
				}
			}
		}
	}
}

// splitDollars splits total whole dollars in proportion to weights, so the
// parts add up to total exactly (largest remainder). nil when every weight is 0.
func splitDollars(total int64, weights []int64) []int64 {
	var sum int64
	for _, w := range weights {
		sum += w
	}
	if sum == 0 || total <= 0 {
		if sum == 0 {
			return nil
		}
		return make([]int64, len(weights))
	}
	out := make([]int64, len(weights))
	rem := make([]int64, len(weights))
	given := int64(0)
	for i, w := range weights {
		// total and weights are bounded (amounts cap at $10M; six months of
		// spending), so the product stays far below int64's limit.
		out[i] = total * w / sum
		rem[i] = total * w % sum
		given += out[i]
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rem[order[a]] > rem[order[b]] })
	for k := 0; given < total; k++ {
		out[order[k%len(order)]]++
		given++
	}
	return out
}

func ceilDollars(cents int64) int64 { return (cents + 99) / 100 * 100 }

// roundDiv divides, rounding half away from zero.
func roundDiv(a, n int64) int64 {
	if a < 0 {
		return -((-a + n/2) / n)
	}
	return (a + n/2) / n
}

// BuilderBudget is one category's amount in a saved plan; nil AmountCents
// means no budget.
type BuilderBudget struct {
	CategoryID  int64
	AmountCents *int64
}

// BuilderSave is a whole plan from the builder.
type BuilderSave struct {
	AppliesFrom string // AppliesFrom*; "" = this month
	// Budgets lists categories to set or clear; categories not listed are
	// left as they are.
	Budgets []BuilderBudget
	// PlannedIncomeCents and Template are remembered for next time (nil and
	// TemplateNone clear them).
	PlannedIncomeCents *int64
	Template           string
}

// BuilderSaved summarizes a saved plan.
type BuilderSaved struct {
	BudgetedCents      int64
	Groups             GroupAmounts // budgets per group
	PlannedIncomeCents *int64
	// LeftCents is income - budgets: savings beyond the savings group, or,
	// negative, how far budgets go over income. 0 without income.
	LeftCents int64
}

// SaveBuilder saves a plan in one transaction: every listed category's
// recurring budget (from this month, or for all months), the planned income,
// and the template. A category whose budget is set or cleared also loses this
// month's one-month override, so the plan applies now.
func (s *Service) SaveBuilder(ctx context.Context, in BuilderSave) (BuilderSaved, error) {
	if in.AppliesFrom == "" {
		in.AppliesFrom = AppliesFromThisMonth
	}
	if in.AppliesFrom != AppliesFromThisMonth && in.AppliesFrom != AppliesFromAllMonths {
		return BuilderSaved{}, &ValidationError{"applies_from", "must be this_month or all_months"}
	}
	if in.Template == "" {
		in.Template = TemplateNone
	}
	if err := validTemplate(in.Template); err != nil {
		return BuilderSaved{}, err
	}
	if p := in.PlannedIncomeCents; p != nil && (*p < 0 || *p > MaxAmountCents) {
		return BuilderSaved{}, &ValidationError{"planned_income_cents", fmt.Sprintf("must be between 0 and %d", int64(MaxAmountCents))}
	}
	// Validate everything before the transaction: inside it only q may be used
	// (the database has one connection).
	cats, err := s.txns.Categories(ctx)
	if err != nil {
		return BuilderSaved{}, err
	}
	byID := make(map[int64]transactions.Category, len(cats))
	for _, c := range cats {
		byID[c.ID] = c
	}
	seen := map[int64]bool{}
	for _, bb := range in.Budgets {
		c, ok := byID[bb.CategoryID]
		if !ok {
			return BuilderSaved{}, &ValidationError{"budgets", fmt.Sprintf("category %d not found", bb.CategoryID)}
		}
		if c.Kind != transfers.KindExpense {
			return BuilderSaved{}, &ValidationError{"budgets", c.Name + " is not an expense category"}
		}
		if seen[bb.CategoryID] {
			return BuilderSaved{}, &ValidationError{"budgets", c.Name + " is listed twice"}
		}
		seen[bb.CategoryID] = true
		if a := bb.AmountCents; a != nil && (*a < 0 || *a > MaxAmountCents) {
			return BuilderSaved{}, &ValidationError{"budgets", fmt.Sprintf("%s: amount must be between 0 and %d", c.Name, int64(MaxAmountCents))}
		}
	}

	now := s.now()
	month := now.Format("2006-01")
	err = s.inTx(ctx, func(q *db.Queries) error {
		for _, bb := range in.Budgets {
			var err error
			if bb.AmountCents != nil {
				err = setDefault(ctx, q, bb.CategoryID, *bb.AmountCents, in.AppliesFrom, now)
			} else {
				err = clearDefault(ctx, q, bb.CategoryID, in.AppliesFrom, now)
			}
			if err != nil {
				return err
			}
			if _, err := q.DeleteBudgetOverride(ctx, db.DeleteBudgetOverrideParams{CategoryID: bb.CategoryID, Month: month}); err != nil {
				return err
			}
		}
		tmpl := sql.NullString{String: in.Template, Valid: in.Template != TemplateNone}
		var income sql.NullInt64
		if in.PlannedIncomeCents != nil {
			income = sql.NullInt64{Int64: *in.PlannedIncomeCents, Valid: true}
		}
		return q.SetBudgetPlan(ctx, db.SetBudgetPlanParams{
			PlannedIncomeCents: income, BudgetTemplate: tmpl, Now: database.FormatTimestamp(now),
		})
	})
	if err != nil {
		return BuilderSaved{}, err
	}

	// Summarize what is now in effect this month, every category included.
	b, err := s.Month(ctx, month)
	if err != nil {
		return BuilderSaved{}, err
	}
	out := BuilderSaved{PlannedIncomeCents: in.PlannedIncomeCents}
	for _, c := range b.Categories {
		if c.BudgetedCents != nil {
			out.BudgetedCents += *c.BudgetedCents
			out.Groups.add(c.Category.BudgetGroup, *c.BudgetedCents)
		}
	}
	if in.PlannedIncomeCents != nil {
		out.LeftCents = *in.PlannedIncomeCents - out.BudgetedCents
	}
	return out, nil
}
