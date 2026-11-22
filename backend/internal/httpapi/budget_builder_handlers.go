package httpapi

import (
	"net/http"
	"strconv"

	"personalfinance/backend/internal/budgets"
)

type groupAmountsJSON struct {
	NeedsCents   int64 `json:"needs_cents"`
	WantsCents   int64 `json:"wants_cents"`
	SavingsCents int64 `json:"savings_cents"`
}

func toGroupAmountsJSON(g budgets.GroupAmounts) groupAmountsJSON {
	return groupAmountsJSON{NeedsCents: g.NeedsCents, WantsCents: g.WantsCents, SavingsCents: g.SavingsCents}
}

type recurringDepositJSON struct {
	Name         string `json:"name"`
	Cadence      string `json:"cadence"`
	Occurrences  int    `json:"occurrences"`
	TypicalCents int64  `json:"typical_cents"`
	MonthlyCents int64  `json:"monthly_cents"`
	LastDate     string `json:"last_date"`
}

type builderIncomeJSON struct {
	PlannedCents          *int64                 `json:"planned_cents"`
	LastMonthCents        int64                  `json:"last_month_cents"`
	Average3Cents         int64                  `json:"average_3_cents"`
	Average6Cents         int64                  `json:"average_6_cents"`
	RecurringMonthlyCents int64                  `json:"recurring_monthly_cents"`
	RecurringDeposits     []recurringDepositJSON `json:"recurring_deposits"`
}

type builderCategoryJSON struct {
	Category           *categoryJSON `json:"category"`
	CurrentBudgetCents *int64        `json:"current_budget_cents"`
	LastMonthCents     int64         `json:"last_month_cents"`
	Average3Cents      int64         `json:"average_3_cents"`
	Average6Cents      int64         `json:"average_6_cents"`
	TransactionCount   int           `json:"transaction_count"`
	SuggestedCents     *int64        `json:"suggested_cents"`
}

func (s *server) budgetBuilder(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var income *int64
	if v := q.Get("income_cents"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "income_cents must be a whole number of cents")
			return
		}
		income = &n
	}
	b, err := s.Budgets.Builder(r.Context(), q.Get("template"), income)
	if err != nil {
		s.reportError(w, r, err)
		return
	}

	in := builderIncomeJSON{
		PlannedCents:          b.Income.PlannedCents,
		LastMonthCents:        b.Income.LastMonthCents,
		Average3Cents:         b.Income.Average3Cents,
		Average6Cents:         b.Income.Average6Cents,
		RecurringMonthlyCents: b.Income.RecurringMonthlyCents,
		RecurringDeposits:     make([]recurringDepositJSON, 0, len(b.Income.RecurringDeposits)),
	}
	for _, d := range b.Income.RecurringDeposits {
		in.RecurringDeposits = append(in.RecurringDeposits, recurringDepositJSON{
			Name: d.Name, Cadence: d.Cadence, Occurrences: d.Occurrences,
			TypicalCents: d.TypicalCents, MonthlyCents: d.MonthlyCents, LastDate: d.LastDate,
		})
	}
	out := struct {
		Month         string                `json:"month"`
		HistoryMonths int                   `json:"history_months"`
		Template      string                `json:"template"`
		SavedTemplate *string               `json:"saved_template"`
		IncomeCents   int64                 `json:"income_cents"`
		Targets       *groupAmountsJSON     `json:"targets"`
		Income        builderIncomeJSON     `json:"income"`
		Categories    []builderCategoryJSON `json:"categories"`
	}{
		Month:         b.Month.String(),
		HistoryMonths: b.HistoryMonths,
		Template:      b.Template,
		SavedTemplate: b.SavedTemplate,
		IncomeCents:   b.IncomeCents,
		Income:        in,
		Categories:    make([]builderCategoryJSON, 0, len(b.Categories)),
	}
	if b.Targets != nil {
		t := toGroupAmountsJSON(*b.Targets)
		out.Targets = &t
	}
	for _, c := range b.Categories {
		out.Categories = append(out.Categories, builderCategoryJSON{
			Category:           toCategoryJSON(&c.Category),
			CurrentBudgetCents: c.CurrentBudgetCents,
			LastMonthCents:     c.LastMonthCents,
			Average3Cents:      c.Average3Cents,
			Average6Cents:      c.Average6Cents,
			TransactionCount:   c.TransactionCount,
			SuggestedCents:     c.SuggestedCents,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) saveBudgetBuilder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AppliesFrom        string `json:"applies_from"`
		Template           string `json:"template"`
		PlannedIncomeCents *int64 `json:"planned_income_cents"`
		Budgets            *[]struct {
			CategoryID  int64  `json:"category_id"`
			AmountCents *int64 `json:"amount_cents"`
		} `json:"budgets"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.Budgets == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "budgets is required")
		return
	}
	save := budgets.BuilderSave{AppliesFrom: in.AppliesFrom, Template: in.Template, PlannedIncomeCents: in.PlannedIncomeCents}
	for _, b := range *in.Budgets {
		save.Budgets = append(save.Budgets, budgets.BuilderBudget{CategoryID: b.CategoryID, AmountCents: b.AmountCents})
	}
	saved, err := s.Budgets.SaveBuilder(r.Context(), save)
	if err != nil {
		s.reportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		BudgetedCents      int64            `json:"budgeted_cents"`
		Groups             groupAmountsJSON `json:"groups"`
		PlannedIncomeCents *int64           `json:"planned_income_cents"`
		LeftCents          int64            `json:"left_cents"`
	}{saved.BudgetedCents, toGroupAmountsJSON(saved.Groups), saved.PlannedIncomeCents, saved.LeftCents})
}
