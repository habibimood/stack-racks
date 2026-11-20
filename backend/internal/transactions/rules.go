package transactions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/rules"
	"personalfinance/backend/internal/transfers"
)

// Rule is a merchant rule. Rules are created from a transaction (UpdateInput
// CreateRule) and can then be re-pointed or deleted.
type Rule struct {
	ID       int64
	Label    string // the merchant, as shown to the owner
	Category Category
	// TransactionCount is how many visible transactions match the merchant
	// (including any whose manual category overrides the rule).
	TransactionCount int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (s *Service) ListRules(ctx context.Context) ([]Rule, error) {
	rows, err := s.q.ListRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	cats, err := categoryMap(ctx, s.q)
	if err != nil {
		return nil, err
	}
	out := make([]Rule, 0, len(rows))
	for _, r := range rows {
		rule, err := ruleFromRow(r.ID, r.Label, r.CategoryID, r.TransactionCount, r.CreatedAt, r.UpdatedAt, cats)
		if err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	return out, nil
}

func (s *Service) GetRule(ctx context.Context, id int64) (Rule, error) {
	list, err := s.ListRules(ctx)
	if err != nil {
		return Rule{}, err
	}
	for _, r := range list {
		if r.ID == id {
			return r, nil
		}
	}
	return Rule{}, ErrRuleNotFound
}

// UpdateRule points a rule at another category. Every matching transaction
// without a manual category follows.
func (s *Service) UpdateRule(ctx context.Context, id, categoryID int64) (Rule, error) {
	err := s.changeRules(ctx, id, func(q *db.Queries, now string) error {
		if err := checkCategoryExists(ctx, q, categoryID); err != nil {
			return err
		}
		return q.UpdateRuleCategory(ctx, db.UpdateRuleCategoryParams{CategoryID: categoryID, Now: now, ID: id})
	})
	if err != nil {
		return Rule{}, err
	}
	return s.GetRule(ctx, id)
}

// DeleteRule removes a rule. Its transactions go back to the bank's category
// (manual categories are untouched).
func (s *Service) DeleteRule(ctx context.Context, id int64) error {
	return s.changeRules(ctx, id, func(q *db.Queries, _ string) error {
		return q.DeleteRule(ctx, id)
	})
}

// changeRules runs change on an existing rule, then re-applies rules and
// re-checks transfer pairs, all in one database transaction.
func (s *Service) changeRules(ctx context.Context, id int64, change func(q *db.Queries, now string) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	now := database.FormatTimestamp(s.now())

	if _, err := q.GetRule(ctx, id); errors.Is(err, sql.ErrNoRows) {
		return ErrRuleNotFound
	} else if err != nil {
		return fmt.Errorf("get rule: %w", err)
	}
	if err := change(q, now); err != nil {
		return err
	}
	if err := rules.Apply(ctx, q, now); err != nil {
		return err
	}
	if err := transfers.Reconcile(ctx, q, now); err != nil {
		return err
	}
	return tx.Commit()
}

func ruleFromRow(id int64, label string, categoryID, count int64, createdAt, updatedAt string, cats map[int64]Category) (Rule, error) {
	c, ok := cats[categoryID]
	if !ok {
		return Rule{}, fmt.Errorf("rule %d: unknown category %d", id, categoryID)
	}
	r := Rule{ID: id, Label: label, Category: c, TransactionCount: count}
	var err error
	if r.CreatedAt, err = database.ParseTimestamp(createdAt); err != nil {
		return Rule{}, err
	}
	if r.UpdatedAt, err = database.ParseTimestamp(updatedAt); err != nil {
		return Rule{}, err
	}
	return r, nil
}
