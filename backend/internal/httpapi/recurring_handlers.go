package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"personalfinance/backend/internal/bills"
)

type billJSON struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Category     *categoryJSON `json:"category"`
	Cadence      string        `json:"cadence"`
	Occurrences  int           `json:"occurrences"`
	TypicalCents int64         `json:"typical_cents"`
	Varies       bool          `json:"varies"`
	MonthlyCents int64         `json:"monthly_cents"`
	YearlyCents  int64         `json:"yearly_cents"`
	FirstDate    string        `json:"first_date"`
	LastDate     string        `json:"last_date"`
	LastCents    int64         `json:"last_cents"`
	NextDate     string        `json:"next_date"`
}

type billEntryJSON struct {
	Date        string `json:"date"`
	Kind        string `json:"kind"`
	SeriesID    string `json:"series_id"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amount_cents"`
	Status      string `json:"status"`
}

type dismissedBillJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DismissedAt string `json:"dismissed_at"`
}

type recurringJSON struct {
	Month        string              `json:"month"`
	Today        string              `json:"today"`
	Bills        []billJSON          `json:"bills"`
	Calendar     []billEntryJSON     `json:"calendar"`
	Dismissed    []dismissedBillJSON `json:"dismissed"`
	MonthlyCents int64               `json:"monthly_cents"`
	YearlyCents  int64               `json:"yearly_cents"`
	PaidCents    int64               `json:"paid_cents"`
	DueCents     int64               `json:"due_cents"`
}

func toRecurringJSON(s bills.Summary) recurringJSON {
	out := recurringJSON{
		Month: s.Month.String(), Today: s.Today,
		Bills:        make([]billJSON, 0, len(s.Bills)),
		Calendar:     make([]billEntryJSON, 0, len(s.Calendar)),
		Dismissed:    make([]dismissedBillJSON, 0, len(s.Dismissed)),
		MonthlyCents: s.MonthlyCents, YearlyCents: s.YearlyCents, PaidCents: s.PaidCents, DueCents: s.DueCents,
	}
	for _, b := range s.Bills {
		ser := b.Series
		out.Bills = append(out.Bills, billJSON{
			ID: b.ID, Name: ser.Name, Category: toCategoryJSON(ser.Category), Cadence: ser.Cadence,
			Occurrences: ser.Occurrences, TypicalCents: ser.TypicalCents, Varies: ser.Varies,
			MonthlyCents: ser.MonthlyCents, YearlyCents: ser.YearlyCents, FirstDate: ser.FirstDate,
			LastDate: ser.LastDate, LastCents: ser.Payments[len(ser.Payments)-1].Cents, NextDate: b.NextDate,
		})
	}
	for _, e := range s.Calendar {
		out.Calendar = append(out.Calendar, billEntryJSON{e.Date, e.Kind, e.SeriesID, e.Name, e.AmountCents, e.Status})
	}
	for _, d := range s.Dismissed {
		out.Dismissed = append(out.Dismissed, dismissedBillJSON{d.ID, d.Name, d.DismissedAt})
	}
	return out
}

func (s *server) listRecurring(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Bills.Summary(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		s.billError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toRecurringJSON(sum))
}

func (s *server) dismissBill(w http.ResponseWriter, r *http.Request) {
	if err := s.Bills.Dismiss(r.Context(), chi.URLParam(r, "billId")); err != nil {
		s.billError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) restoreBill(w http.ResponseWriter, r *http.Request) {
	if err := s.Bills.Restore(r.Context(), chi.URLParam(r, "billId")); err != nil {
		s.billError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) billError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *bills.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case errors.Is(err, bills.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "bill not found")
	default:
		s.internalError(w, r, err)
	}
}
