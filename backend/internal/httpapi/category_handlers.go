package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"personalfinance/backend/internal/transactions"
)

type categoryInputJSON struct {
	Name        *string `json:"name"`
	Kind        *string `json:"kind"`
	Color       *string `json:"color"`
	BudgetGroup *string `json:"budget_group"`
	Icon        *string `json:"icon"`
}

func (in categoryInputJSON) input() transactions.CategoryInput {
	return transactions.CategoryInput{Name: in.Name, Kind: in.Kind, Color: in.Color, BudgetGroup: in.BudgetGroup, Icon: in.Icon}
}

func (s *server) createCategory(w http.ResponseWriter, r *http.Request) {
	var in categoryInputJSON
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	c, err := s.Transactions.CreateCategory(r.Context(), in.input())
	if err != nil {
		s.categoryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCategoryJSON(&c))
}

func (s *server) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "categoryId", "category not found")
	if !ok {
		return
	}
	var in categoryInputJSON
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.Name == nil && in.Kind == nil && in.Color == nil && in.BudgetGroup == nil && in.Icon == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "request body must contain at least one of name, kind, color, budget_group, icon")
		return
	}
	c, err := s.Transactions.UpdateCategory(r.Context(), id, in.input())
	if err != nil {
		s.categoryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCategoryJSON(&c))
}

func (s *server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "categoryId", "category not found")
	if !ok {
		return
	}
	if err := s.Transactions.DeleteCategory(r.Context(), id); err != nil {
		s.categoryError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type ruleJSON struct {
	ID               int64         `json:"id"`
	Label            string        `json:"label"`
	Category         *categoryJSON `json:"category"`
	TransactionCount int64         `json:"transaction_count"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

func toRuleJSON(r transactions.Rule) ruleJSON {
	return ruleJSON{
		ID:               r.ID,
		Label:            r.Label,
		Category:         toCategoryJSON(&r.Category),
		TransactionCount: r.TransactionCount,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

func (s *server) listRules(w http.ResponseWriter, r *http.Request) {
	list, err := s.Transactions.ListRules(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := struct {
		Rules []ruleJSON `json:"rules"`
	}{Rules: make([]ruleJSON, 0, len(list))}
	for _, rule := range list {
		out.Rules = append(out.Rules, toRuleJSON(rule))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) updateRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "ruleId", "rule not found")
	if !ok {
		return
	}
	var in struct {
		CategoryID *int64 `json:"category_id"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.CategoryID == nil || *in.CategoryID < 1 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "category_id must be a category id")
		return
	}
	rule, err := s.Transactions.UpdateRule(r.Context(), id, *in.CategoryID)
	if err != nil {
		s.categoryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toRuleJSON(rule))
}

func (s *server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "ruleId", "rule not found")
	if !ok {
		return
	}
	if err := s.Transactions.DeleteRule(r.Context(), id); err != nil {
		s.categoryError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// categoryError maps errors from category and rule operations.
func (s *server) categoryError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *transactions.ValidationError
	var ce *transactions.ConflictError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case errors.As(err, &ce):
		writeError(w, http.StatusConflict, codeConflict, ce.Message)
	case errors.Is(err, transactions.ErrCategoryNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "category not found")
	case errors.Is(err, transactions.ErrRuleNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "rule not found")
	default:
		s.internalError(w, r, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request, param, notFound string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, param), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, codeNotFound, notFound)
		return 0, false
	}
	return id, true
}
