package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/plaid"
)

type plaidItemJSON struct {
	ID              int64      `json:"id"`
	InstitutionID   *string    `json:"institution_id"`
	InstitutionName *string    `json:"institution_name"`
	Status          string     `json:"status"`
	LastErrorCode   *string    `json:"last_error_code"`
	LastSyncedAt    *time.Time `json:"last_synced_at"`
	CreatedAt       time.Time  `json:"created_at"`
	AccountCount    int64      `json:"account_count"`
}

func toPlaidItemJSON(it banksync.Item) plaidItemJSON {
	return plaidItemJSON{
		ID:              it.ID,
		InstitutionID:   it.InstitutionID,
		InstitutionName: it.InstitutionName,
		Status:          it.Status,
		LastErrorCode:   it.LastErrorCode,
		LastSyncedAt:    it.LastSyncedAt,
		CreatedAt:       it.CreatedAt,
		AccountCount:    it.AccountCount,
	}
}

// requirePlaid rejects requests when Plaid is not configured.
func (s *server) requirePlaid(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.BankSync == nil {
			writeError(w, http.StatusServiceUnavailable, codePlaidNotConfigured, "Plaid is not configured on this server")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) listPlaidItems(w http.ResponseWriter, r *http.Request) {
	items, err := s.BankSync.ListItems(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Items []plaidItemJSON `json:"items"`
	}{Items: make([]plaidItemJSON, 0, len(items))}
	for _, it := range items {
		out.Items = append(out.Items, toPlaidItemJSON(it))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createSandboxItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstitutionID string `json:"institution_id"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
			return
		}
	}
	item, err := s.BankSync.LinkSandboxItem(r.Context(), req.InstitutionID)
	if err != nil {
		s.plaidError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPlaidItemJSON(item))
}

func (s *server) deletePlaidItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "itemId"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, codeNotFound, "linked institution not found")
		return
	}
	if err := s.BankSync.RemoveItem(r.Context(), id); err != nil {
		s.plaidError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type syncResultJSON struct {
	Added    int           `json:"added"`
	Modified int           `json:"modified"`
	Removed  int           `json:"removed"`
	Skipped  int           `json:"skipped"`
	Item     plaidItemJSON `json:"item"`
}

// syncPlaidItem pulls new transactions for one Item now. Free at Plaid: it
// reads already-fetched data and never calls /transactions/refresh.
func (s *server) syncPlaidItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "itemId"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, codeNotFound, "linked institution not found")
		return
	}
	res, err := s.BankSync.SyncItem(r.Context(), id)
	if err != nil {
		s.plaidError(w, r, err)
		return
	}
	item, err := s.BankSync.GetItem(r.Context(), id)
	if err != nil {
		s.plaidError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, syncResultJSON{
		Added: res.Added, Modified: res.Modified, Removed: res.Removed, Skipped: res.Skipped,
		Item: toPlaidItemJSON(item),
	})
}

func (s *server) plaidError(w http.ResponseWriter, r *http.Request, err error) {
	var pe *plaid.Error
	switch {
	case errors.Is(err, banksync.ErrItemNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "linked institution not found")
	case errors.Is(err, banksync.ErrAlreadyLinked):
		writeError(w, http.StatusConflict, codeConflict, "this institution is already linked; each link is billed separately")
	case errors.Is(err, banksync.ErrSandboxOnly):
		writeError(w, http.StatusNotFound, codeNotFound, "not found")
	case errors.Is(err, banksync.ErrSyncRetriesExhausted):
		writeError(w, http.StatusServiceUnavailable, codeUpstreamError, err.Error())
	case plaid.ErrorCode(err) == plaid.CodeItemLoginRequired:
		writeError(w, http.StatusBadGateway, codeUpstreamError, "the bank needs you to log in again (ITEM_LOGIN_REQUIRED)")
	case plaid.ErrorCode(err) == plaid.CodeProductNotReady:
		writeError(w, http.StatusServiceUnavailable, codeUpstreamError, "the bank's transactions are not ready yet; try again in a few minutes (PRODUCT_NOT_READY)")
	case errors.As(err, &pe):
		// The Plaid error code is safe to surface; the message may not be.
		s.Logger.WarnContext(r.Context(), "plaid error", "route", routePattern(r), "err", err)
		writeError(w, http.StatusBadGateway, codeUpstreamError, "bank data provider error: "+pe.ErrorCode)
	default:
		s.internalError(w, r, err)
	}
}
