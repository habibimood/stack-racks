package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"personalfinance/backend/internal/transactions"
)

type tagRefJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toTagRefJSON(t *transactions.TagRef) *tagRefJSON {
	if t == nil {
		return nil
	}
	return &tagRefJSON{ID: t.ID, Name: t.Name}
}

type tagJSON struct {
	ID               int64     `json:"id"`
	Name             string    `json:"name"`
	TransactionCount int64     `json:"transaction_count"`
	CashEntryCount   int64     `json:"cash_entry_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func toTagJSON(t transactions.Tag) tagJSON {
	return tagJSON{
		ID: t.ID, Name: t.Name, TransactionCount: t.TransactionCount, CashEntryCount: t.CashEntryCount,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

type cashEntryJSON struct {
	ID          int64     `json:"id"`
	TagID       int64     `json:"tag_id"`
	Date        string    `json:"date"`
	AmountCents int64     `json:"amount_cents"`
	Description string    `json:"description"`
	Notes       *string   `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toCashEntryJSON(e transactions.CashEntry) cashEntryJSON {
	return cashEntryJSON{
		ID: e.ID, TagID: e.TagID, Date: e.Date, AmountCents: e.AmountCents, Description: e.Description,
		Notes: e.Notes, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

func (s *server) listTags(w http.ResponseWriter, r *http.Request) {
	list, err := s.Transactions.ListTags(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Tags []tagJSON `json:"tags"`
	}{Tags: make([]tagJSON, 0, len(list))}
	for _, t := range list {
		out.Tags = append(out.Tags, toTagJSON(t))
	}
	writeJSON(w, http.StatusOK, out)
}

type tagNameJSON struct {
	Name *string `json:"name"`
}

func (s *server) createTag(w http.ResponseWriter, r *http.Request) {
	var in tagNameJSON
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.Name == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "name is required")
		return
	}
	t, err := s.Transactions.CreateTag(r.Context(), *in.Name)
	if err != nil {
		s.tagError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTagJSON(t))
}

func (s *server) updateTag(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "tagId", "tag not found")
	if !ok {
		return
	}
	var in tagNameJSON
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.Name == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "name is required")
		return
	}
	t, err := s.Transactions.RenameTag(r.Context(), id, *in.Name)
	if err != nil {
		s.tagError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTagJSON(t))
}

func (s *server) deleteTag(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "tagId", "tag not found")
	if !ok {
		return
	}
	if err := s.Transactions.DeleteTag(r.Context(), id); err != nil {
		s.tagError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cashEntryInputJSON keeps raw notes so null (clear) differs from absent.
type cashEntryInputJSON struct {
	Date        *string         `json:"date"`
	AmountCents *int64          `json:"amount_cents"`
	Description *string         `json:"description"`
	Notes       json.RawMessage `json:"notes"`
}

func (in cashEntryInputJSON) input() (transactions.CashEntryInput, string) {
	out := transactions.CashEntryInput{Date: in.Date, AmountCents: in.AmountCents, Description: in.Description}
	if in.Notes != nil {
		out.SetNotes = true
		if !bytes.Equal(bytes.TrimSpace(in.Notes), []byte("null")) && json.Unmarshal(in.Notes, &out.Notes) != nil {
			return out, "notes must be a string or null"
		}
	}
	return out, ""
}

func (s *server) createCashEntry(w http.ResponseWriter, r *http.Request) {
	tagID, ok := pathID(w, r, "tagId", "tag not found")
	if !ok {
		return
	}
	var raw cashEntryInputJSON
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	in, msg := raw.input()
	if msg != "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, msg)
		return
	}
	e, err := s.Transactions.CreateCashEntry(r.Context(), tagID, in)
	if err != nil {
		s.tagError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCashEntryJSON(e))
}

func (s *server) updateCashEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "cashEntryId", "cash entry not found")
	if !ok {
		return
	}
	var raw cashEntryInputJSON
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	in, msg := raw.input()
	if msg == "" && in.Date == nil && in.AmountCents == nil && in.Description == nil && !in.SetNotes {
		msg = "request body must contain at least one of date, amount_cents, description, notes"
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, msg)
		return
	}
	e, err := s.Transactions.UpdateCashEntry(r.Context(), id, in)
	if err != nil {
		s.tagError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCashEntryJSON(e))
}

func (s *server) deleteCashEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "cashEntryId", "cash entry not found")
	if !ok {
		return
	}
	if err := s.Transactions.DeleteCashEntry(r.Context(), id); err != nil {
		s.tagError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// bulkUpdateTransactions takes transaction_ids plus any of category_id,
// tag_id or tag_name, and hidden, with the same meaning as on a single edit.
func (s *server) bulkUpdateTransactions(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	var ids []int64
	if v, ok := raw["transaction_ids"]; !ok || json.Unmarshal(v, &ids) != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "transaction_ids must be a list of transaction ids")
		return
	}
	delete(raw, "transaction_ids")
	for _, k := range []string{"display_name", "notes", "create_rule"} {
		if _, ok := raw[k]; ok {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, k+" can't be changed in bulk; only category_id, tag_id or tag_name, and hidden")
			return
		}
	}
	if len(raw) == 0 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "request body must contain at least one of category_id, tag_id, tag_name, hidden")
		return
	}
	one, msg := parseTransactionUpdate(raw)
	if msg != "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, msg)
		return
	}
	n, err := s.Transactions.BulkUpdate(r.Context(), transactions.BulkInput{
		IDs: ids, SetCategory: one.SetCategory, CategoryID: one.CategoryID, Tag: one.Tag, Hidden: one.Hidden,
	})
	if err != nil {
		s.tagError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Updated int `json:"updated"`
	}{n})
}

// tagReport: GET /reports/tags/{tagId}?account_id=1&account_id=2&include_cash=true.
// No account_id means every account.
func (s *server) tagReport(w http.ResponseWriter, r *http.Request) {
	tagID, ok := pathID(w, r, "tagId", "tag not found")
	if !ok {
		return
	}
	q := r.URL.Query()
	var accounts []int64
	for _, v := range q["account_id"] {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "account_id must be a positive integer")
			return
		}
		accounts = append(accounts, id)
	}
	includeCash := false
	if v := q.Get("include_cash"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "include_cash must be true or false")
			return
		}
		includeCash = b
	}
	rep, err := s.Transactions.TagReport(r.Context(), tagID, accounts, includeCash)
	if err != nil {
		s.tagError(w, r, err)
		return
	}
	type categoryTotalJSON struct {
		Category         *categoryJSON `json:"category"`
		AmountCents      int64         `json:"amount_cents"`
		TransactionCount int           `json:"transaction_count"`
	}
	out := struct {
		Tag           tagJSON           `json:"tag"`
		IncludeCash   bool              `json:"include_cash"`
		SpendingCents int64             `json:"spending_cents"`
		CashCents     int64             `json:"cash_cents"`
		TotalCents    int64             `json:"total_cents"`
		Categories    []categoryTotalJSON `json:"categories"`
		Transactions  []transactionJSON `json:"transactions"`
		CashEntries   []cashEntryJSON   `json:"cash_entries"`
	}{
		Tag: toTagJSON(rep.Tag), IncludeCash: includeCash,
		SpendingCents: rep.SpendingCents, CashCents: rep.CashCents, TotalCents: rep.TotalCents,
		Categories:   make([]categoryTotalJSON, 0, len(rep.Categories)),
		Transactions: make([]transactionJSON, 0, len(rep.Transactions)),
		CashEntries:  make([]cashEntryJSON, 0, len(rep.CashEntries)),
	}
	for _, c := range rep.Categories {
		out.Categories = append(out.Categories, categoryTotalJSON{toCategoryJSON(c.Category), c.SpendingCents, c.TransactionCount})
	}
	for _, t := range rep.Transactions {
		out.Transactions = append(out.Transactions, toTransactionJSON(t))
	}
	for _, e := range rep.CashEntries {
		out.CashEntries = append(out.CashEntries, toCashEntryJSON(e))
	}
	writeJSON(w, http.StatusOK, out)
}

// tagError maps errors from tag, cash entry, and bulk operations.
func (s *server) tagError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *transactions.ValidationError
	var ce *transactions.ConflictError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case errors.As(err, &ce):
		writeError(w, http.StatusConflict, codeConflict, ce.Message)
	case errors.Is(err, transactions.ErrTagNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "tag not found")
	case errors.Is(err, transactions.ErrCashEntryNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "cash entry not found")
	default:
		s.internalError(w, r, err)
	}
}
