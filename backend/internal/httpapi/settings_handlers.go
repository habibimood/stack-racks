package httpapi

import (
	"errors"
	"net/http"
	"time"

	"personalfinance/backend/internal/settings"
)

type settingsJSON struct {
	ReportView         string    `json:"report_view"`
	BudgetAlertPercent int64     `json:"budget_alert_percent"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func toSettingsJSON(s settings.Settings) settingsJSON {
	return settingsJSON{ReportView: s.ReportView, BudgetAlertPercent: s.BudgetAlertPercent, UpdatedAt: s.UpdatedAt}
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	out, err := s.Settings.Get(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSettingsJSON(out))
}

func (s *server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReportView         *string `json:"report_view"`
		BudgetAlertPercent *int64  `json:"budget_alert_percent"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.ReportView == nil && in.BudgetAlertPercent == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "request body must contain report_view or budget_alert_percent")
		return
	}
	out, err := s.Settings.Update(r.Context(), settings.Update{ReportView: in.ReportView, BudgetAlertPercent: in.BudgetAlertPercent})
	var ve *settings.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toSettingsJSON(out))
	}
}
