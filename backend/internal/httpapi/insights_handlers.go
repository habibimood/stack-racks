package httpapi

import (
	"errors"
	"net/http"

	"personalfinance/backend/internal/insights"
)

type categoryChangeJSON struct {
	Category      *categoryJSON `json:"category"`
	AmountCents   int64         `json:"amount_cents"`
	PreviousCents int64         `json:"previous_cents"`
	ChangeCents   int64         `json:"change_cents"`
	ChangePercent *int64        `json:"change_percent"`
}

type overspendJSON struct {
	Category         *categoryJSON `json:"category"`
	StreakMonths     int           `json:"streak_months"`
	Since            string        `json:"since"`
	OverCents        int64         `json:"over_cents"`
	AverageOverCents int64         `json:"average_over_cents"`
	BudgetedCents    int64         `json:"budgeted_cents"`
	SpentCents       int64         `json:"spent_cents"`
}

type savingsPointJSON struct {
	IncomeCents   int64  `json:"income_cents"`
	SpendingCents int64  `json:"spending_cents"`
	SavedCents    int64  `json:"saved_cents"`
	RateBP        *int64 `json:"rate_bp"`
}

type monthSavingsJSON struct {
	Month string `json:"month"`
	savingsPointJSON
}

type savingsJSON struct {
	Month      savingsPointJSON   `json:"month"`
	Trend      []monthSavingsJSON `json:"trend"`
	YearToDate savingsPointJSON   `json:"year_to_date"`
	AllTime    savingsPointJSON   `json:"all_time"`
	Since      *string            `json:"since"`
}

type insightsJSON struct {
	Month         string               `json:"month"`
	Today         string               `json:"today"`
	ThroughDay    *int                 `json:"through_day"`
	TopCategories []categoryChangeJSON `json:"top_categories"`
	StreakThrough string               `json:"streak_through"`
	Overspending  []overspendJSON      `json:"overspending"`
	Savings       savingsJSON          `json:"savings"`
}

func toSavingsPointJSON(p insights.SavingsPoint) savingsPointJSON {
	return savingsPointJSON{p.IncomeCents, p.SpendingCents, p.SavedCents, p.RateBP}
}

func toInsightsJSON(in insights.Insights) insightsJSON {
	out := insightsJSON{
		Month: in.Month.String(), Today: in.Today, StreakThrough: in.StreakThrough.String(),
		TopCategories: make([]categoryChangeJSON, 0, len(in.TopCategories)),
		Overspending:  make([]overspendJSON, 0, len(in.Overspending)),
		Savings: savingsJSON{
			Month:      toSavingsPointJSON(in.Savings.Month),
			Trend:      make([]monthSavingsJSON, 0, len(in.Savings.Trend)),
			YearToDate: toSavingsPointJSON(in.Savings.YearToDate),
			AllTime:    toSavingsPointJSON(in.Savings.AllTime),
		},
	}
	if in.ThroughDay > 0 {
		d := in.ThroughDay
		out.ThroughDay = &d
	}
	if in.Savings.Since != "" {
		s := in.Savings.Since
		out.Savings.Since = &s
	}
	for _, c := range in.TopCategories {
		out.TopCategories = append(out.TopCategories, categoryChangeJSON{
			toCategoryJSON(c.Category), c.AmountCents, c.PreviousCents, c.ChangeCents, c.ChangePercent,
		})
	}
	for _, o := range in.Overspending {
		cat := o.Category
		out.Overspending = append(out.Overspending, overspendJSON{
			toCategoryJSON(&cat), o.StreakMonths, o.Since.String(), o.OverCents, o.AverageOverCents, o.BudgetedCents, o.SpentCents,
		})
	}
	for _, t := range in.Savings.Trend {
		out.Savings.Trend = append(out.Savings.Trend, monthSavingsJSON{t.Month.String(), toSavingsPointJSON(t.SavingsPoint)})
	}
	return out
}

func (s *server) getInsights(w http.ResponseWriter, r *http.Request) {
	in, err := s.Insights.Get(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		var ve *insights.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
			return
		}
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toInsightsJSON(in))
}
