package transactions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/transfers"
)

// Where a transaction's effective category comes from.
const (
	CategorySourceManual = "manual"
	CategorySourceRule   = "rule"
	CategorySourceBank   = "bank"
)

const maxCategoryNameLen = 50

var (
	ErrCategoryNotFound = errors.New("category not found")
	ErrRuleNotFound     = errors.New("rule not found")
)

// ConflictError means the request is valid but cannot be done in the current
// state. Message is safe to show to the client.
type ConflictError struct{ Message string }

func (e *ConflictError) Error() string { return e.Message }

func categoryFromRow(r db.Category) Category {
	return Category{
		ID:            r.ID,
		Name:          r.Name,
		Kind:          r.Kind,
		PlaidPrimary:  strPtr(r.PlaidPrimary),
		PlaidDetailed: strPtr(r.PlaidDetailed),
		Custom:        r.Custom == 1,
	}
}

func checkCategoryExists(ctx context.Context, q *db.Queries, id int64) error {
	if _, err := q.GetCategory(ctx, id); errors.Is(err, sql.ErrNoRows) {
		return &ValidationError{"category_id", "is not a known category; see GET /api/v1/categories"}
	} else if err != nil {
		return fmt.Errorf("get category: %w", err)
	}
	return nil
}

// CategoryInput creates a category or changes one. On update, nil fields are
// left unchanged.
type CategoryInput struct {
	Name *string
	Kind *string
}

func validKind(k string) bool {
	return k == "expense" || k == "income" || k == "transfer"
}

// validateCategory trims and checks name and kind. excludeID is the category
// being renamed (0 on create), so keeping its own name is not a conflict.
func validateCategory(ctx context.Context, q *db.Queries, name, kind string, excludeID int64) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", &ValidationError{"name", "is required"}
	}
	if utf8.RuneCountInString(name) > maxCategoryNameLen {
		return "", &ValidationError{"name", fmt.Sprintf("must be at most %d characters", maxCategoryNameLen)}
	}
	if !validKind(kind) {
		return "", &ValidationError{"kind", "must be expense, income, or transfer"}
	}
	taken, err := q.CategoryNameTaken(ctx, db.CategoryNameTakenParams{Name: name, ExcludeID: excludeID})
	if err != nil {
		return "", fmt.Errorf("check category name: %w", err)
	}
	if taken {
		return "", &ConflictError{"A category with that name already exists."}
	}
	return name, nil
}

// CreateCategory adds a custom category. Kind defaults to expense.
func (s *Service) CreateCategory(ctx context.Context, in CategoryInput) (Category, error) {
	name, kind := "", "expense"
	if in.Name != nil {
		name = *in.Name
	}
	if in.Kind != nil {
		kind = *in.Kind
	}
	name, err := validateCategory(ctx, s.q, name, kind, 0)
	if err != nil {
		return Category{}, err
	}
	id, err := s.q.InsertCustomCategory(ctx, db.InsertCustomCategoryParams{
		Name: name, Kind: kind, Now: database.FormatTimestamp(s.now()),
	})
	if err != nil {
		return Category{}, fmt.Errorf("insert category: %w", err)
	}
	return s.category(ctx, s.q, id)
}

// UpdateCategory renames a custom category or changes its kind. Changing the
// kind changes how its transactions count in reports, so transfer pairs are
// re-checked.
func (s *Service) UpdateCategory(ctx context.Context, id int64, in CategoryInput) (Category, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Category{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	cur, err := s.customCategory(ctx, q, id)
	if err != nil {
		return Category{}, err
	}
	name, kind := cur.Name, cur.Kind
	if in.Name != nil {
		name = *in.Name
	}
	if in.Kind != nil {
		kind = *in.Kind
	}
	if name, err = validateCategory(ctx, q, name, kind, id); err != nil {
		return Category{}, err
	}
	if err := q.UpdateCustomCategory(ctx, db.UpdateCustomCategoryParams{Name: name, Kind: kind, ID: id}); err != nil {
		return Category{}, fmt.Errorf("update category: %w", err)
	}
	if kind != cur.Kind {
		if err := transfers.Reconcile(ctx, q, database.FormatTimestamp(s.now())); err != nil {
			return Category{}, err
		}
	}
	out, err := s.category(ctx, q, id)
	if err != nil {
		return Category{}, err
	}
	if err := tx.Commit(); err != nil {
		return Category{}, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

// DeleteCategory deletes a custom category that nothing uses. Transactions
// categorized into it by hand, or rules pointing at it, must be moved first.
// Transactions the bank removed don't count: they are hidden everywhere, so
// their manual category is cleared.
func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	if _, err := s.customCategory(ctx, q, id); err != nil {
		return err
	}
	nTxns, err := q.CountManualCategoryTransactions(ctx, sql.NullInt64{Int64: id, Valid: true})
	if err != nil {
		return fmt.Errorf("count category transactions: %w", err)
	}
	nRules, err := q.CountCategoryRules(ctx, id)
	if err != nil {
		return fmt.Errorf("count category rules: %w", err)
	}
	if msg := categoryInUseMessage(nTxns, nRules); msg != "" {
		return &ConflictError{msg}
	}
	if err := q.ClearRemovedTransactionsCategory(ctx, db.ClearRemovedTransactionsCategoryParams{
		Now: database.FormatTimestamp(s.now()), CategoryID: sql.NullInt64{Int64: id, Valid: true},
	}); err != nil {
		return fmt.Errorf("clear removed transactions: %w", err)
	}
	if err := q.DeleteCustomCategory(ctx, id); err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	return tx.Commit()
}

func categoryInUseMessage(txns, rules int64) string {
	switch {
	case txns > 0 && rules > 0:
		return fmt.Sprintf("Category has %s and %s. Re-categorize the transactions and change or delete the rules before deleting it.",
			plural(txns, "transaction"), plural(rules, "rule"))
	case txns > 0:
		return fmt.Sprintf("Category has %s. Re-categorize them before deleting it.", plural(txns, "transaction"))
	case rules > 0:
		return fmt.Sprintf("Category is used by %s. Change or delete those rules before deleting it.", plural(rules, "rule"))
	}
	return ""
}

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func (s *Service) category(ctx context.Context, q *db.Queries, id int64) (Category, error) {
	r, err := q.GetCategory(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, ErrCategoryNotFound
	}
	if err != nil {
		return Category{}, fmt.Errorf("get category: %w", err)
	}
	return categoryFromRow(r), nil
}

func (s *Service) customCategory(ctx context.Context, q *db.Queries, id int64) (Category, error) {
	c, err := s.category(ctx, q, id)
	if err != nil {
		return Category{}, err
	}
	if !c.Custom {
		return Category{}, &ConflictError{"Built-in categories can't be renamed or deleted."}
	}
	return c, nil
}
