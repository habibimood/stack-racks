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

	"personalfinance/backend/internal/transactions"
)

type categoryJSON struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	PlaidPrimary *string `json:"plaid_primary"`
	Custom       bool    `json:"custom"`
	DefaultName  *string `json:"default_name"`
	Color        string  `json:"color"`
	BudgetGroup  string  `json:"budget_group"`
	Icon         string  `json:"icon"`
}

func toCategoryJSON(c *transactions.Category) *categoryJSON {
	if c == nil {
		return nil
	}
	return &categoryJSON{
		ID: c.ID, Name: c.Name, Kind: c.Kind, PlaidPrimary: c.PlaidPrimary, Custom: c.Custom, DefaultName: c.DefaultName, Color: c.Color,
		BudgetGroup: c.BudgetGroup, Icon: c.Icon,
	}
}

type transactionJSON struct {
	ID                    int64         `json:"id"`
	AccountID             int64         `json:"account_id"`
	Date                  string        `json:"date"`
	AuthorizedDate        *string       `json:"authorized_date"`
	AmountCents           int64         `json:"amount_cents"`
	Name                  string        `json:"name"`
	Description           string        `json:"description"`
	MerchantName          *string       `json:"merchant_name"`
	MerchantLogoURL       *string       `json:"merchant_logo_url"`
	DisplayName           *string       `json:"display_name"`
	Category              *categoryJSON `json:"category"`
	CategorySource        *string       `json:"category_source"`
	CategoryOverridden    bool          `json:"category_overridden"`
	RuleID                *int64        `json:"rule_id"`
	BankCategory          *categoryJSON `json:"bank_category"`
	PlaidCategoryDetailed *string       `json:"plaid_category_detailed"`
	Notes                 *string       `json:"notes"`
	Hidden                bool          `json:"hidden"`
	Tag                   *tagRefJSON   `json:"tag"`
	Pending               bool          `json:"pending"`
	Flow                  string        `json:"flow"`
	CountedCents          int64         `json:"counted_cents"`
	PaidBackCents         int64         `json:"paid_back_cents"`
	Payback               *paybackJSON  `json:"payback"`
	CashWithdrawal        bool          `json:"cash_withdrawal"`
	CashLinesCents        int64         `json:"cash_lines_cents"`
	CashLine              *cashLineJSON `json:"cash_line"`
	TransferMatchID       *int64        `json:"transfer_match_id"`
	Removed               bool          `json:"removed"`
	RemovedAt             *time.Time    `json:"removed_at"`
	Source                string        `json:"source"`
	CreatedAt             time.Time     `json:"created_at"`
	UpdatedAt             time.Time     `json:"updated_at"`
}

// cashLineJSON marks a report's copy of a withdrawal standing for one of its
// cash lines.
type cashLineJSON struct {
	EntryID     int64  `json:"entry_id"`
	Description string `json:"description"`
	Date        string `json:"date"`
}

type paybackTargetJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Date        string `json:"date"`
	AmountCents int64  `json:"amount_cents"`
}

type paybackPartJSON struct {
	Category *categoryJSON `json:"category"`
	Cents    int64         `json:"cents"`
}

type paybackJSON struct {
	For          *paybackTargetJSON `json:"for_transaction"`
	Tag          bool               `json:"tag"`
	AppliedCents int64              `json:"applied_cents"`
	Parts        []paybackPartJSON  `json:"parts"`
}

func toPaybackJSON(p *transactions.Payback) *paybackJSON {
	if p == nil {
		return nil
	}
	out := &paybackJSON{Tag: p.Tag, AppliedCents: p.AppliedCents, Parts: make([]paybackPartJSON, 0, len(p.Parts))}
	if p.For != nil {
		out.For = &paybackTargetJSON{ID: p.For.ID, Name: p.For.Name, Date: p.For.Date, AmountCents: p.For.AmountCents}
	}
	for _, part := range p.Parts {
		out.Parts = append(out.Parts, paybackPartJSON{Category: toCategoryJSON(part.Category), Cents: part.Cents})
	}
	return out
}

func toCashLineJSON(l *transactions.CashLine) *cashLineJSON {
	if l == nil {
		return nil
	}
	return &cashLineJSON{EntryID: l.EntryID, Description: l.Description, Date: l.Date}
}

func toTransactionJSON(t transactions.Transaction) transactionJSON {
	var source *string
	if t.CategorySource != "" {
		source = &t.CategorySource
	}
	return transactionJSON{
		CategorySource:        source,
		RuleID:                t.RuleID,
		ID:                    t.ID,
		AccountID:             t.AccountID,
		Date:                  t.Date,
		AuthorizedDate:        t.AuthorizedDate,
		AmountCents:           t.AmountCents,
		Name:                  t.Name,
		Description:           t.Description,
		MerchantName:          t.MerchantName,
		MerchantLogoURL:       t.MerchantLogoURL,
		DisplayName:           t.DisplayName,
		Category:              toCategoryJSON(t.Category),
		CategoryOverridden:    t.CategoryOverridden,
		BankCategory:          toCategoryJSON(t.BankCategory),
		PlaidCategoryDetailed: t.PlaidCategoryDetailed,
		Notes:                 t.Notes,
		Hidden:                t.Hidden,
		Tag:                   toTagRefJSON(t.Tag),
		Pending:               t.Pending,
		Flow:                  t.Flow,
		CountedCents:          t.CountedCents(),
		PaidBackCents:         t.PaidBackCents,
		Payback:               toPaybackJSON(t.Payback),
		CashWithdrawal:        t.CashWithdrawal,
		CashLinesCents:        t.CashLinesCents,
		CashLine:              toCashLineJSON(t.CashLine),
		TransferMatchID:       t.TransferMatchID,
		Removed:               t.RemovedAt != nil,
		RemovedAt:             t.RemovedAt,
		Source:                t.Source,
		CreatedAt:             t.CreatedAt,
		UpdatedAt:             t.UpdatedAt,
	}
}

func (s *server) listCategories(w http.ResponseWriter, r *http.Request) {
	list, err := s.Transactions.Categories(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Categories []*categoryJSON `json:"categories"`
	}{Categories: make([]*categoryJSON, 0, len(list))}
	for i := range list {
		out.Categories = append(out.Categories, toCategoryJSON(&list[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) listTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var f transactions.ListFilter
	var msg string

	parseID := func(name string) *int64 {
		v := q.Get(name)
		if v == "" || msg != "" {
			return nil
		}
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			msg = name + " must be a positive integer"
			return nil
		}
		return &id
	}
	parseBool := func(name string) bool {
		v := q.Get(name)
		if v == "" || msg != "" {
			return false
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			msg = name + " must be true or false"
		}
		return b
	}
	optional := func(name string) *string {
		if v := q.Get(name); v != "" {
			return &v
		}
		return nil
	}

	f.AccountID = parseID("account_id")
	f.CategoryID = parseID("category_id")
	f.TagID = parseID("tag_id")
	f.IncludeHidden = parseBool("include_hidden")
	f.IncludeRemoved = parseBool("include_removed")
	f.From, f.To = optional("from"), optional("to")
	f.Cursor = q.Get("cursor")
	if v := q.Get("limit"); v != "" && msg == "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			msg = "limit must be a positive integer"
		}
		f.Limit = n
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, msg)
		return
	}

	page, err := s.Transactions.List(r.Context(), f)
	if err != nil {
		s.transactionError(w, r, err)
		return
	}
	out := struct {
		Transactions []transactionJSON `json:"transactions"`
		NextCursor   *string           `json:"next_cursor"`
	}{Transactions: make([]transactionJSON, 0, len(page.Transactions))}
	for _, t := range page.Transactions {
		out.Transactions = append(out.Transactions, toTransactionJSON(t))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := transactionID(w, r)
	if !ok {
		return
	}
	t, err := s.Transactions.Get(r.Context(), id)
	if err != nil {
		s.transactionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransactionJSON(t))
}

func (s *server) updateTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := transactionID(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	in, msg := parseTransactionUpdate(raw)
	if msg != "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, msg)
		return
	}
	t, err := s.Transactions.Update(r.Context(), id, in)
	if err != nil {
		s.transactionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransactionJSON(t))
}

// parseTransactionUpdate accepts only the user-editable fields. Bank fields
// (amount, date, description, ...) are read-only and rejected by name.
func parseTransactionUpdate(raw map[string]json.RawMessage) (transactions.UpdateInput, string) {
	var in transactions.UpdateInput
	if len(raw) == 0 {
		return in, "request body must contain at least one of category_id, display_name, notes, hidden, tag_id, tag_name, payback_for_id, payback_tag"
	}
	if _, ok := raw["create_rule"]; ok && len(raw) == 1 {
		return in, "create_rule requires a category_id"
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		v := raw[k]
		isNull := bytes.Equal(bytes.TrimSpace(v), []byte("null"))
		switch k {
		case "category_id":
			in.SetCategory = true
			if !isNull {
				var id int64
				if json.Unmarshal(v, &id) != nil || id < 1 {
					return in, "category_id must be a category id or null (null reverts to the rule's or bank's category)"
				}
				in.CategoryID = &id
			}
		case "display_name":
			in.SetDisplayName = true
			if !isNull && json.Unmarshal(v, &in.DisplayName) != nil {
				return in, "display_name must be a string or null"
			}
		case "notes":
			in.SetNotes = true
			if !isNull && json.Unmarshal(v, &in.Notes) != nil {
				return in, "notes must be a string or null"
			}
		case "hidden":
			var b bool
			if isNull || json.Unmarshal(v, &b) != nil {
				return in, "hidden must be a boolean"
			}
			in.Hidden = &b
		case "tag_id":
			in.Tag.Set = true
			if !isNull {
				var id int64
				if json.Unmarshal(v, &id) != nil || id < 1 {
					return in, "tag_id must be a tag id or null (null removes the tag)"
				}
				in.Tag.ID = &id
			}
		case "tag_name":
			in.Tag.Set = true
			var name string
			if isNull || json.Unmarshal(v, &name) != nil {
				return in, "tag_name must be a string (use tag_id null to remove the tag)"
			}
			in.Tag.Name = &name
		case "create_rule":
			if isNull || json.Unmarshal(v, &in.CreateRule) != nil {
				return in, "create_rule must be a boolean"
			}
		case "payback_for_id":
			in.Payback.SetFor = true
			if !isNull {
				var id int64
				if json.Unmarshal(v, &id) != nil || id < 1 {
					return in, "payback_for_id must be a transaction id or null (null ends the payback)"
				}
				in.Payback.For = &id
			}
		case "payback_tag":
			var b bool
			if isNull || json.Unmarshal(v, &b) != nil {
				return in, "payback_tag must be a boolean"
			}
			in.Payback.Tag = &b
		default:
			return in, "field \"" + k + "\" cannot be changed; only category_id, display_name, notes, hidden, the tag (tag_id or tag_name), and the payback (payback_for_id or payback_tag) are editable (plus create_rule)"
		}
	}
	return in, ""
}

// listPaybackTargets: GET /transactions/{id}/payback-targets. The purchases
// the money received in this transaction can pay back, newest first.
func (s *server) listPaybackTargets(w http.ResponseWriter, r *http.Request) {
	id, ok := transactionID(w, r)
	if !ok {
		return
	}
	list, err := s.Transactions.PaybackTargets(r.Context(), id)
	if err != nil {
		s.transactionError(w, r, err)
		return
	}
	type target struct {
		Transaction    transactionJSON `json:"transaction"`
		RemainingCents int64           `json:"remaining_cents"`
	}
	out := struct {
		Targets []target `json:"targets"`
	}{Targets: make([]target, 0, len(list))}
	for _, o := range list {
		out.Targets = append(out.Targets, target{Transaction: toTransactionJSON(o.Transaction), RemainingCents: o.RemainingCents})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) transactionError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *transactions.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case errors.Is(err, transactions.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "transaction not found")
	default:
		s.internalError(w, r, err)
	}
}

func transactionID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "transactionId"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, codeNotFound, "transaction not found")
		return 0, false
	}
	return id, true
}
