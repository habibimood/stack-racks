package httpapi

import (
	"net/http"

	"personalfinance/backend/internal/alerts"
)

type alertJSON struct {
	Key           string  `json:"key"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	AmountCents   int64   `json:"amount_cents"`
	BudgetedCents *int64  `json:"budgeted_cents"`
	Percent       *int64  `json:"percent"`
	Date          *string `json:"date"`
	Month         *string `json:"month"`
	// TransactionCount: sync alerts only.
	TransactionCount *int64 `json:"transaction_count"`
}

func toAlertJSON(a alerts.Alert) alertJSON {
	out := alertJSON{Key: a.Key, Kind: a.Kind, Name: a.Name, AmountCents: a.AmountCents}
	switch a.Kind {
	case alerts.KindBudgetNear, alerts.KindBudgetReached:
		out.BudgetedCents, out.Percent, out.Month = &a.BudgetedCents, &a.Percent, &a.Month
	case alerts.KindBillDue, alerts.KindBillLate:
		out.Date = &a.Date
	case alerts.KindSyncComplete:
		out.TransactionCount = &a.TransactionCount
	}
	return out
}

// listAlerts: GET /alerts. What deserves a phone notification right now; the
// phone shows each key once.
func (s *server) listAlerts(w http.ResponseWriter, r *http.Request) {
	list, err := alerts.NewService(s.Budgets, s.Bills, s.BankSync).List(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Alerts []alertJSON `json:"alerts"`
	}{Alerts: make([]alertJSON, 0, len(list))}
	for _, a := range list {
		out.Alerts = append(out.Alerts, toAlertJSON(a))
	}
	writeJSON(w, http.StatusOK, out)
}
