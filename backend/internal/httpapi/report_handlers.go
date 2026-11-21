package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/reports"
)

type totalsJSON struct {
	IncomeCents             int64 `json:"income_cents"`
	SpendingCents           int64 `json:"spending_cents"`
	NetSavingsCents         int64 `json:"net_savings_cents"`
	SentToPeopleCents       int64 `json:"sent_to_people_cents"`
	ReceivedFromPeopleCents int64 `json:"received_from_people_cents"`
	NetCashFlowCents        int64 `json:"net_cash_flow_cents"`
}

func toTotalsJSON(t reports.Totals) totalsJSON {
	return totalsJSON{
		IncomeCents:             t.IncomeCents,
		SpendingCents:           t.SpendingCents,
		NetSavingsCents:         t.NetSavingsCents(),
		SentToPeopleCents:       t.SentToPeopleCents,
		ReceivedFromPeopleCents: t.ReceivedFromPeopleCents,
		NetCashFlowCents:        t.NetCashFlowCents(),
	}
}

type categoryTotalJSON struct {
	Category         *categoryJSON `json:"category"`
	AmountCents      int64         `json:"amount_cents"`
	TransactionCount int           `json:"transaction_count"`
}

func toCategoryTotals(list []reports.CategoryTotal) []categoryTotalJSON {
	out := make([]categoryTotalJSON, 0, len(list))
	for _, c := range list {
		out = append(out, categoryTotalJSON{Category: toCategoryJSON(c.Category), AmountCents: c.AmountCents, TransactionCount: c.TransactionCount})
	}
	return out
}

type accountTotalJSON struct {
	AccountID     int64  `json:"account_id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	Color         string `json:"color"`
	SpendingCents int64  `json:"spending_cents"`
	IncomeCents   int64  `json:"income_cents"`
}

type merchantTotalJSON struct {
	Name             string `json:"name"`
	SpendingCents    int64  `json:"spending_cents"`
	TransactionCount int    `json:"transaction_count"`
}

type trendPointJSON struct {
	Month string `json:"month"`
	totalsJSON
}

type monthlyReportJSON struct {
	Month              string              `json:"month"`
	AccountID          *int64              `json:"account_id"`
	Totals             totalsJSON          `json:"totals"`
	SpendingByCategory []categoryTotalJSON `json:"spending_by_category"`
	IncomeByCategory   []categoryTotalJSON `json:"income_by_category"`
	Accounts           []accountTotalJSON  `json:"accounts"`
	TopMerchants       []merchantTotalJSON `json:"top_merchants"`
	Trend              []trendPointJSON    `json:"trend"`
}

func (s *server) monthlyReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var accountID *int64
	if v := q.Get("account_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "account_id must be a positive integer")
			return
		}
		accountID = &id
	}
	months := 0
	if v := q.Get("months"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "months must be a positive integer")
			return
		}
		months = n
	}
	rep, err := s.Reports.Monthly(r.Context(), q.Get("month"), accountID, months)
	if err != nil {
		s.reportError(w, r, err)
		return
	}

	out := monthlyReportJSON{
		Month:              rep.Month.String(),
		AccountID:          rep.AccountID,
		Totals:             toTotalsJSON(rep.Totals),
		SpendingByCategory: toCategoryTotals(rep.SpendingCategory),
		IncomeByCategory:   toCategoryTotals(rep.IncomeCategory),
		Accounts:           make([]accountTotalJSON, 0, len(rep.Accounts)),
		TopMerchants:       make([]merchantTotalJSON, 0, len(rep.TopMerchants)),
		Trend:              make([]trendPointJSON, 0, len(rep.Trend)),
	}
	for _, a := range rep.Accounts {
		out.Accounts = append(out.Accounts, accountTotalJSON{AccountID: a.AccountID, Name: a.Name, Type: a.Type, Color: a.Color, SpendingCents: a.SpendingCents, IncomeCents: a.IncomeCents})
	}
	for _, m := range rep.TopMerchants {
		out.TopMerchants = append(out.TopMerchants, merchantTotalJSON{Name: m.Name, SpendingCents: m.SpendingCents, TransactionCount: m.TransactionCount})
	}
	for _, p := range rep.Trend {
		out.Trend = append(out.Trend, trendPointJSON{Month: p.Month.String(), totalsJSON: toTotalsJSON(p.Totals)})
	}
	writeJSON(w, http.StatusOK, out)
}

// monthlyCategoryTransactions lists the transactions behind one category
// total of the monthly report. category_id is an id or "none".
func (s *server) monthlyCategoryTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var categoryID *int64
	switch v := q.Get("category_id"); v {
	case "":
		writeError(w, http.StatusBadRequest, codeInvalidRequest, `category_id is required (an id or "none")`)
		return
	case "none":
	default:
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, `category_id must be a positive integer or "none"`)
			return
		}
		categoryID = &id
	}
	d, err := s.Reports.CategoryTransactions(r.Context(), q.Get("month"), q.Get("flow"), categoryID)
	if err != nil {
		s.reportError(w, r, err)
		return
	}
	out := struct {
		Month        string            `json:"month"`
		Flow         string            `json:"flow"`
		TotalCents   int64             `json:"total_cents"`
		Transactions []transactionJSON `json:"transactions"`
	}{Month: d.Month.String(), Flow: d.Flow, TotalCents: d.TotalCents, Transactions: make([]transactionJSON, 0, len(d.Transactions))}
	for _, t := range d.Transactions {
		out.Transactions = append(out.Transactions, toTransactionJSON(t))
	}
	writeJSON(w, http.StatusOK, out)
}

type categoryBudgetJSON struct {
	Category         *categoryJSON `json:"category"`
	DefaultCents     *int64        `json:"default_cents"`
	OverrideCents    *int64        `json:"override_cents"`
	BudgetedCents    *int64        `json:"budgeted_cents"`
	SpentCents       int64         `json:"spent_cents"`
	RemainingCents   *int64        `json:"remaining_cents"`
	ProjectedCents   int64         `json:"projected_cents"`
	Alert            string        `json:"alert"`
	TransactionCount int           `json:"transaction_count"`
}

type budgetPeriodJSON struct {
	Status      string `json:"status"`
	DaysInMonth int    `json:"days_in_month"`
	DaysElapsed int    `json:"days_elapsed"`
}

type overCategoryJSON struct {
	Category  *categoryJSON `json:"category"`
	OverCents int64         `json:"over_cents"`
}

type budgetTotalsJSON struct {
	BudgetedCents            int64 `json:"budgeted_cents"`
	SpentCents               int64 `json:"spent_cents"`
	SpentInBudgetedCents     int64 `json:"spent_in_budgeted_cents"`
	RemainingCents           int64 `json:"remaining_cents"`
	UnbudgetedSpendingCents  int64 `json:"unbudgeted_spending_cents"`
	ProjectedInBudgetedCents int64 `json:"projected_in_budgeted_cents"`
}

func (s *server) monthBudget(w http.ResponseWriter, r *http.Request) {
	b, err := s.Budgets.Month(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		s.reportError(w, r, err)
		return
	}
	out := struct {
		Month      string               `json:"month"`
		Period     budgetPeriodJSON     `json:"period"`
		Categories []categoryBudgetJSON `json:"categories"`
		Totals     budgetTotalsJSON     `json:"totals"`
		TopOver    []overCategoryJSON   `json:"top_over"`
		AlertPct   int64                `json:"alert_percent"`
	}{
		Month:      b.Month.String(),
		AlertPct:   b.AlertPercent,
		Period:     budgetPeriodJSON{Status: b.Period.Status, DaysInMonth: b.Period.DaysInMonth, DaysElapsed: b.Period.DaysElapsed},
		TopOver:    make([]overCategoryJSON, 0, len(b.TopOver)),
		Categories: make([]categoryBudgetJSON, 0, len(b.Categories)),
		Totals: budgetTotalsJSON{
			BudgetedCents:            b.Totals.BudgetedCents,
			SpentCents:               b.Totals.SpentCents,
			SpentInBudgetedCents:     b.Totals.SpentInBudgetedCents,
			RemainingCents:           b.Totals.RemainingCents,
			UnbudgetedSpendingCents:  b.Totals.UnbudgetedSpendingCents,
			ProjectedInBudgetedCents: b.Totals.ProjectedInBudgetedCents,
		},
	}
	for i := range b.TopOver {
		o := &b.TopOver[i]
		out.TopOver = append(out.TopOver, overCategoryJSON{Category: toCategoryJSON(&o.Category), OverCents: o.OverCents})
	}
	for i := range b.Categories {
		c := &b.Categories[i]
		out.Categories = append(out.Categories, categoryBudgetJSON{
			Category:         toCategoryJSON(&c.Category),
			DefaultCents:     c.DefaultCents,
			OverrideCents:    c.OverrideCents,
			BudgetedCents:    c.BudgetedCents,
			SpentCents:       c.SpentCents,
			RemainingCents:   c.RemainingCents,
			ProjectedCents:   c.ProjectedCents,
			Alert:            c.Alert,
			TransactionCount: c.TransactionCount,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

type budgetHistoryMonthJSON struct {
	Month                string `json:"month"`
	BudgetedCents        int64  `json:"budgeted_cents"`
	SpentInBudgetedCents int64  `json:"spent_in_budgeted_cents"`
	RemainingCents       int64  `json:"remaining_cents"`
	OverCategoryCount    int    `json:"over_category_count"`
}

func (s *server) budgetHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	n := 12
	if v := q.Get("months"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "months must be an integer")
			return
		}
		n = parsed
	}
	h, err := s.Budgets.History(r.Context(), q.Get("month"), n)
	if err != nil {
		s.reportError(w, r, err)
		return
	}
	out := struct {
		Months []budgetHistoryMonthJSON `json:"months"`
	}{Months: make([]budgetHistoryMonthJSON, 0, len(h))}
	for _, m := range h {
		out.Months = append(out.Months, budgetHistoryMonthJSON{
			Month:                m.Month.String(),
			BudgetedCents:        m.BudgetedCents,
			SpentInBudgetedCents: m.SpentInBudgetedCents,
			RemainingCents:       m.RemainingCents,
			OverCategoryCount:    m.OverCategoryCount,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// decodeAmount reads {"amount_cents": <integer>}. Fractional or non-numeric
// amounts are rejected by the decoder.
func decodeAmount(w http.ResponseWriter, r *http.Request) (int64, bool) {
	var in struct {
		AmountCents *int64 `json:"amount_cents"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return 0, false
	}
	if in.AmountCents == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "amount_cents is required")
		return 0, false
	}
	return *in.AmountCents, true
}

type budgetAmountJSON struct {
	CategoryID  int64   `json:"category_id"`
	Month       *string `json:"month"`
	AmountCents int64   `json:"amount_cents"`
}

func (s *server) setBudgetDefault(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "categoryId", "category not found")
	if !ok {
		return
	}
	var in struct {
		AmountCents *int64 `json:"amount_cents"`
		AppliesFrom string `json:"applies_from"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.AmountCents == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "amount_cents is required")
		return
	}
	amount := *in.AmountCents
	if err := s.Budgets.SetDefault(r.Context(), id, amount, in.AppliesFrom); err != nil {
		s.reportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, budgetAmountJSON{CategoryID: id, AmountCents: amount})
}

func (s *server) clearBudgetDefault(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "categoryId", "category not found")
	if !ok {
		return
	}
	if err := s.Budgets.ClearDefault(r.Context(), id); err != nil {
		s.reportError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) setBudgetOverride(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "categoryId", "category not found")
	if !ok {
		return
	}
	amount, ok := decodeAmount(w, r)
	if !ok {
		return
	}
	month := chi.URLParam(r, "month")
	if err := s.Budgets.SetOverride(r.Context(), id, month, amount); err != nil {
		s.reportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, budgetAmountJSON{CategoryID: id, Month: &month, AmountCents: amount})
}

func (s *server) clearBudgetOverride(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "categoryId", "category not found")
	if !ok {
		return
	}
	if err := s.Budgets.ClearOverride(r.Context(), id, chi.URLParam(r, "month")); err != nil {
		s.reportError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reportError maps errors from reports and budgets.
func (s *server) reportError(w http.ResponseWriter, r *http.Request, err error) {
	var rve *reports.ValidationError
	var bve *budgets.ValidationError
	switch {
	case errors.As(err, &rve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, rve.Error())
	case errors.As(err, &bve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, bve.Error())
	case errors.Is(err, reports.ErrAccountNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "account not found")
	case errors.Is(err, budgets.ErrCategoryNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "category not found")
	default:
		s.internalError(w, r, err)
	}
}
