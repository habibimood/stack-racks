-- name: GetCategory :one
SELECT * FROM categories WHERE id = sqlc.arg(id);

-- Case-insensitive name lookup, ignoring one category (the one being renamed).
-- name: CategoryNameTaken :one
SELECT EXISTS (
    SELECT 1 FROM categories
    WHERE name = sqlc.arg(name) COLLATE NOCASE AND id <> sqlc.arg(exclude_id)
) AS taken;

-- name: InsertCustomCategory :one
INSERT INTO categories (name, kind, color, custom, created_at)
VALUES (sqlc.arg(name), sqlc.arg(kind), sqlc.arg(color), 1, sqlc.arg(now))
RETURNING id;

-- name: UpdateCustomCategory :exec
UPDATE categories
SET name = sqlc.arg(name),
    kind = sqlc.arg(kind)
WHERE id = sqlc.arg(id) AND custom = 1;

-- name: DeleteCustomCategory :exec
DELETE FROM categories WHERE id = sqlc.arg(id) AND custom = 1;

-- Transactions the owner put in this category by hand, excluding ones the bank
-- removed (see ClearRemovedTransactionsCategory).
-- name: CountManualCategoryTransactions :one
SELECT count(*) FROM transactions WHERE category_id = sqlc.arg(category_id) AND removed_at IS NULL;

-- name: CountCategoryCashEntries :one
SELECT count(*) FROM cash_entries WHERE category_id = sqlc.arg(category_id);

-- name: CountCategoryRules :one
SELECT count(*) FROM category_rules WHERE category_id = sqlc.arg(category_id);

-- name: ListRules :many
SELECT r.id, r.match_key, r.label, r.category_id, r.created_at, r.updated_at,
       (SELECT count(*) FROM transactions t
        WHERE t.match_key = r.match_key AND t.removed_at IS NULL) AS transaction_count
FROM category_rules r
ORDER BY r.label COLLATE NOCASE, r.id;

-- name: GetRule :one
SELECT * FROM category_rules WHERE id = sqlc.arg(id);

-- Creating a rule for a merchant that already has one replaces its category.
-- name: UpsertRule :one
INSERT INTO category_rules (match_key, label, category_id, created_at, updated_at)
VALUES (sqlc.arg(match_key), sqlc.arg(label), sqlc.arg(category_id), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (match_key) DO UPDATE
SET label       = excluded.label,
    category_id = excluded.category_id,
    updated_at  = excluded.updated_at
RETURNING id;

-- name: UpdateRuleCategory :exec
UPDATE category_rules
SET category_id = sqlc.arg(category_id),
    updated_at  = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: DeleteRule :exec
DELETE FROM category_rules WHERE id = sqlc.arg(id);

-- name: ListTransactionsMissingMatchKey :many
SELECT id, merchant_name, description FROM transactions WHERE match_key IS NULL;

-- name: SetTransactionMatchKey :exec
UPDATE transactions SET match_key = sqlc.arg(match_key) WHERE id = sqlc.arg(id);

-- Sets every transaction's rule_category_id from the rule matching its
-- match_key (NULL when none). Only rows that change are touched.
-- name: ApplyRules :execrows
UPDATE transactions
SET rule_category_id = (SELECT r.category_id FROM category_rules r WHERE r.match_key = transactions.match_key),
    updated_at       = sqlc.arg(now)
WHERE rule_category_id IS NOT (SELECT r.category_id FROM category_rules r WHERE r.match_key = transactions.match_key);

-- Removed transactions are invisible in lists and reports, so they do not block
-- deleting a category; their manual category is cleared instead.
-- name: ClearRemovedTransactionsCategory :exec
UPDATE transactions
SET category_id = NULL,
    updated_at  = sqlc.arg(now)
WHERE category_id = sqlc.arg(category_id) AND removed_at IS NOT NULL;

-- name: ListRuleIDsByMatchKey :many
SELECT id, match_key FROM category_rules;

-- name: SetCategoryColor :exec
UPDATE categories SET color = sqlc.arg(color) WHERE id = sqlc.arg(id);

-- name: SetCategoryIcon :exec
UPDATE categories SET icon = sqlc.arg(icon) WHERE id = sqlc.arg(id);

-- name: ListCategoryColors :many
SELECT color FROM categories;

-- name: CountCustomCategories :one
SELECT count(*) FROM categories WHERE custom = 1;

-- name: SetCategoryBudgetGroup :exec
UPDATE categories SET budget_group = sqlc.arg(budget_group) WHERE id = sqlc.arg(id);

-- Renames any category, built-in included.
-- name: RenameCategory :exec
UPDATE categories SET name = sqlc.arg(name) WHERE id = sqlc.arg(id);
