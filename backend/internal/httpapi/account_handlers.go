package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"personalfinance/backend/internal/accounts"
)

type accountJSON struct {
	ID                  int64      `json:"id"`
	Name                string     `json:"name"`
	Type                string     `json:"type"`
	Institution         *string    `json:"institution"`
	OpeningBalanceCents int64      `json:"opening_balance_cents"`
	OpeningBalanceDate  *string    `json:"opening_balance_date"`
	Color               string     `json:"color"`
	Archived            bool       `json:"archived"`
	ArchivedAt          *time.Time `json:"archived_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`

	Linked      bool         `json:"linked"`
	PlaidItemID *int64       `json:"plaid_item_id"`
	Mask        *string      `json:"mask"`
	Balance     *balanceJSON `json:"balance"`
}

type balanceJSON struct {
	CurrentCents   *int64    `json:"current_cents"`
	AvailableCents *int64    `json:"available_cents"`
	LimitCents     *int64    `json:"limit_cents"`
	AsOf           time.Time `json:"as_of"`
}

func toAccountJSON(a accounts.Account) accountJSON {
	var bal *balanceJSON
	if a.Balance != nil {
		bal = &balanceJSON{
			CurrentCents:   a.Balance.CurrentCents,
			AvailableCents: a.Balance.AvailableCents,
			LimitCents:     a.Balance.LimitCents,
			AsOf:           a.Balance.AsOf,
		}
	}
	return accountJSON{
		Linked:              a.Linked(),
		PlaidItemID:         a.PlaidItemID,
		Mask:                a.Mask,
		Balance:             bal,
		ID:                  a.ID,
		Name:                a.Name,
		Type:                string(a.Type),
		Institution:         a.Institution,
		OpeningBalanceCents: a.OpeningBalanceCents,
		OpeningBalanceDate:  a.OpeningBalanceDate,
		Color:               a.Color,
		Archived:            a.ArchivedAt != nil,
		ArchivedAt:          a.ArchivedAt,
		CreatedAt:           a.CreatedAt,
		UpdatedAt:           a.UpdatedAt,
	}
}

type accountListJSON struct {
	Accounts []accountJSON `json:"accounts"`
}

type accountCreateJSON struct {
	Name                string  `json:"name"`
	Type                string  `json:"type"`
	Institution         *string `json:"institution"`
	OpeningBalanceCents int64   `json:"opening_balance_cents"`
	OpeningBalanceDate  *string `json:"opening_balance_date"`
}

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request) {
	includeArchived := false
	if v := r.URL.Query().Get("include_archived"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "include_archived must be true or false")
			return
		}
		includeArchived = b
	}

	list, err := s.Accounts.List(r.Context(), includeArchived)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := accountListJSON{Accounts: make([]accountJSON, 0, len(list))}
	for _, a := range list {
		out.Accounts = append(out.Accounts, toAccountJSON(a))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createAccount(w http.ResponseWriter, r *http.Request) {
	var req accountCreateJSON
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	a, err := s.Accounts.Create(r.Context(), accounts.CreateInput{
		Name:                req.Name,
		Type:                accounts.Type(req.Type),
		Institution:         req.Institution,
		OpeningBalanceCents: req.OpeningBalanceCents,
		OpeningBalanceDate:  req.OpeningBalanceDate,
	})
	if err != nil {
		s.accountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAccountJSON(a))
}

func (s *server) getAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	a, err := s.Accounts.Get(r.Context(), id)
	if err != nil {
		s.accountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccountJSON(a))
}

func (s *server) updateAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}

	// Decode to raw fields first so "absent" and "null" can be told apart.
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	in, msg := parseAccountUpdate(raw)
	if msg != "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, msg)
		return
	}

	a, err := s.Accounts.Update(r.Context(), id, in)
	if err != nil {
		s.accountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccountJSON(a))
}

// parseAccountUpdate maps a PATCH body to UpdateInput. It returns a non-empty
// client-safe message on error.
func parseAccountUpdate(raw map[string]json.RawMessage) (accounts.UpdateInput, string) {
	var in accounts.UpdateInput
	if raw == nil || len(raw) == 0 {
		return in, "request body must contain at least one field"
	}

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys) // deterministic error messages

	for _, k := range keys {
		v := raw[k]
		isNull := bytes.Equal(bytes.TrimSpace(v), []byte("null"))
		switch k {
		case "name":
			if isNull || json.Unmarshal(v, &in.Name) != nil {
				return in, "name must be a string"
			}
		case "type":
			var t string
			if isNull || json.Unmarshal(v, &t) != nil {
				return in, "type must be a string"
			}
			at := accounts.Type(t)
			in.Type = &at
		case "institution":
			in.SetInstitution = true
			if !isNull && json.Unmarshal(v, &in.Institution) != nil {
				return in, "institution must be a string or null"
			}
		case "opening_balance_cents":
			var c int64
			if isNull || json.Unmarshal(v, &c) != nil {
				return in, "opening_balance_cents must be an integer number of cents"
			}
			in.OpeningBalanceCents = &c
		case "opening_balance_date":
			in.SetOpeningBalanceDate = true
			if !isNull && json.Unmarshal(v, &in.OpeningBalanceDate) != nil {
				return in, "opening_balance_date must be a string or null"
			}
		case "archived":
			var b bool
			if isNull || json.Unmarshal(v, &b) != nil {
				return in, "archived must be a boolean"
			}
			in.Archived = &b
		case "color":
			var c string
			if isNull || json.Unmarshal(v, &c) != nil {
				return in, "color must be a string"
			}
			in.Color = &c
		default:
			return in, "unknown field \"" + k + "\""
		}
	}
	return in, ""
}

func (s *server) accountError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *accounts.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case errors.Is(err, accounts.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "account not found")
	default:
		s.internalError(w, r, err)
	}
}

func accountID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "accountId"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, codeNotFound, "account not found")
		return 0, false
	}
	return id, true
}
