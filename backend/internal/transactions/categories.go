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
		DefaultName:   strPtr(r.DefaultName),
		Color:         r.Color,
		BudgetGroup:   r.BudgetGroup,
		Icon:          r.Icon,
	}
}

const maxIconLen = 50

// validIcon checks the shape of a Material Symbols name (lowercase letters,
// digits, underscores). Which names exist is the client's concern: it falls
// back to a generic icon for one it doesn't have.
func validIcon(icon string) error {
	ok := len(icon) >= 1 && len(icon) <= maxIconLen
	for i := 0; ok && i < len(icon); i++ {
		c := icon[i]
		ok = (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
	}
	if !ok {
		return &ValidationError{"icon", "must be a Material Symbols name like restaurant"}
	}
	return nil
}

// customPalette colors new custom categories, first unused color first. The
// built-in categories use other colors (migration 00009, which also uses this
// palette for custom categories that existed before colors).
var customPalette = []string{
	"#f43f5e", "#0369a1", "#15803d", "#b45309", "#7e22ce",
	"#0f766e", "#c2410c", "#4338ca", "#a16207", "#be185d",
}

// normalizeColor accepts #rrggbb in any case and returns it lowercased.
func normalizeColor(c string) (string, error) {
	c = strings.ToLower(strings.TrimSpace(c))
	ok := len(c) == 7 && c[0] == '#'
	for i := 1; ok && i < len(c); i++ {
		ok = (c[i] >= '0' && c[i] <= '9') || (c[i] >= 'a' && c[i] <= 'f')
	}
	if !ok {
		return "", &ValidationError{"color", "must be a hex color like #22c55e"}
	}
	return c, nil
}

// nextCustomColor is the first palette color no category uses, or, when all
// are taken, the palette cycled by the number of custom categories.
func nextCustomColor(ctx context.Context, q *db.Queries) (string, error) {
	used, err := q.ListCategoryColors(ctx)
	if err != nil {
		return "", fmt.Errorf("list category colors: %w", err)
	}
	taken := make(map[string]bool, len(used))
	for _, c := range used {
		taken[c] = true
	}
	for _, c := range customPalette {
		if !taken[c] {
			return c, nil
		}
	}
	n, err := q.CountCustomCategories(ctx)
	if err != nil {
		return "", fmt.Errorf("count custom categories: %w", err)
	}
	return customPalette[n%int64(len(customPalette))], nil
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
	Name        *string
	Kind        *string
	Color       *string
	BudgetGroup *string
	Icon        *string
}

// Budget groups of expense categories (budget builder).
const (
	BudgetGroupNeeds   = "needs"
	BudgetGroupWants   = "wants"
	BudgetGroupSavings = "savings"
)

func validKind(k string) bool {
	return k == "expense" || k == "income" || k == "transfer"
}

func validBudgetGroup(g string) error {
	if g != BudgetGroupNeeds && g != BudgetGroupWants && g != BudgetGroupSavings {
		return &ValidationError{"budget_group", "must be needs, wants, or savings"}
	}
	return nil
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

// CreateCategory adds a custom category. Kind defaults to expense; color
// defaults to the next unused palette color; budget group defaults to wants.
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
	var color string
	if in.Color != nil {
		color, err = normalizeColor(*in.Color)
	} else {
		color, err = nextCustomColor(ctx, s.q)
	}
	if err != nil {
		return Category{}, err
	}
	if in.BudgetGroup != nil {
		if err := validBudgetGroup(*in.BudgetGroup); err != nil {
			return Category{}, err
		}
	}
	if in.Icon != nil {
		if err := validIcon(*in.Icon); err != nil {
			return Category{}, err
		}
	}
	id, err := s.q.InsertCustomCategory(ctx, db.InsertCustomCategoryParams{
		Name: name, Kind: kind, Color: color, Now: database.FormatTimestamp(s.now()),
	})
	if err != nil {
		return Category{}, fmt.Errorf("insert category: %w", err)
	}
	if in.Icon != nil {
		if err := s.q.SetCategoryIcon(ctx, db.SetCategoryIconParams{Icon: *in.Icon, ID: id}); err != nil {
			return Category{}, fmt.Errorf("set category icon: %w", err)
		}
	}
	if in.BudgetGroup != nil {
		if err := s.q.SetCategoryBudgetGroup(ctx, db.SetCategoryBudgetGroupParams{BudgetGroup: *in.BudgetGroup, ID: id}); err != nil {
			return Category{}, fmt.Errorf("set budget group: %w", err)
		}
	}
	return s.category(ctx, s.q, id)
}

// UpdateCategory changes a category's name, color, budget group or icon, or a
// custom category's kind. Built-in categories keep their kind (it follows the
// bank's category). Changing the kind changes how its transactions count in
// reports, so transfer pairs are re-checked.
func (s *Service) UpdateCategory(ctx context.Context, id int64, in CategoryInput) (Category, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Category{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	var cur Category
	if in.Kind != nil {
		cur, err = s.customCategory(ctx, q, id)
	} else {
		cur, err = s.category(ctx, q, id)
	}
	if err != nil {
		return Category{}, err
	}
	if in.Color != nil {
		color, err := normalizeColor(*in.Color)
		if err != nil {
			return Category{}, err
		}
		if err := q.SetCategoryColor(ctx, db.SetCategoryColorParams{Color: color, ID: id}); err != nil {
			return Category{}, fmt.Errorf("set category color: %w", err)
		}
	}
	if in.BudgetGroup != nil {
		if err := validBudgetGroup(*in.BudgetGroup); err != nil {
			return Category{}, err
		}
		if err := q.SetCategoryBudgetGroup(ctx, db.SetCategoryBudgetGroupParams{BudgetGroup: *in.BudgetGroup, ID: id}); err != nil {
			return Category{}, fmt.Errorf("set budget group: %w", err)
		}
	}
	if in.Icon != nil {
		if err := validIcon(*in.Icon); err != nil {
			return Category{}, err
		}
		if err := q.SetCategoryIcon(ctx, db.SetCategoryIconParams{Icon: *in.Icon, ID: id}); err != nil {
			return Category{}, fmt.Errorf("set category icon: %w", err)
		}
	}
	if in.Name != nil || in.Kind != nil {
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
		if cur.Custom {
			err = q.UpdateCustomCategory(ctx, db.UpdateCustomCategoryParams{Name: name, Kind: kind, ID: id})
		} else {
			err = q.RenameCategory(ctx, db.RenameCategoryParams{Name: name, ID: id})
		}
		if err != nil {
			return Category{}, fmt.Errorf("update category: %w", err)
		}
		if kind != cur.Kind {
			if err := transfers.Reconcile(ctx, q, database.FormatTimestamp(s.now())); err != nil {
				return Category{}, err
			}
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
	nCash, err := q.CountCategoryCashEntries(ctx, sql.NullInt64{Int64: id, Valid: true})
	if err != nil {
		return fmt.Errorf("count category cash entries: %w", err)
	}
	if nCash > 0 {
		return &ConflictError{fmt.Sprintf("Category is used by %s. Change their category before deleting it.", plural(nCash, "cash entry"))}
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
	if strings.HasSuffix(word, "y") {
		return fmt.Sprintf("%d %sies", n, strings.TrimSuffix(word, "y"))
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
		return Category{}, &ConflictError{"Built-in categories can't be deleted or change type. You can rename them and change their color and icon."}
	}
	return c, nil
}
