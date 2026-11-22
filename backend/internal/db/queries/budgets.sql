-- Each category's recurring budget in effect for a month: the history row with
-- the latest from_month <= month. Categories whose recurring budget was removed
-- (NULL amount) are left out.
-- name: ListBudgetDefaultsAsOf :many
SELECT h.category_id, CAST(h.amount_cents AS INTEGER) AS amount_cents
FROM budget_default_history h
WHERE h.amount_cents IS NOT NULL
  AND h.from_month = (
    SELECT MAX(h2.from_month) FROM budget_default_history h2
    WHERE h2.category_id = h.category_id AND h2.from_month <= sqlc.arg(month)
  );

-- name: ListBudgetOverrides :many
SELECT category_id, amount_cents FROM budget_overrides WHERE month = sqlc.arg(month);

-- name: CountBudgetDefaultHistory :one
SELECT COUNT(*) FROM budget_default_history WHERE category_id = sqlc.arg(category_id);

-- name: UpsertBudgetDefaultFrom :exec
INSERT INTO budget_default_history (category_id, from_month, amount_cents, updated_at)
VALUES (sqlc.arg(category_id), sqlc.arg(from_month), sqlc.narg(amount_cents), sqlc.arg(now))
ON CONFLICT (category_id, from_month) DO UPDATE
SET amount_cents = excluded.amount_cents,
    updated_at   = excluded.updated_at;

-- Drops history rows from a month on (a change "from this month" replaces any
-- later ones).
-- name: DeleteBudgetDefaultsFrom :exec
DELETE FROM budget_default_history
WHERE category_id = sqlc.arg(category_id) AND from_month >= sqlc.arg(from_month);

-- name: DeleteBudgetDefaultHistory :exec
DELETE FROM budget_default_history WHERE category_id = sqlc.arg(category_id);

-- name: UpsertBudgetOverride :exec
INSERT INTO budget_overrides (category_id, month, amount_cents, updated_at)
VALUES (sqlc.arg(category_id), sqlc.arg(month), sqlc.arg(amount_cents), sqlc.arg(now))
ON CONFLICT (category_id, month) DO UPDATE
SET amount_cents = excluded.amount_cents,
    updated_at   = excluded.updated_at;

-- name: DeleteBudgetOverride :execrows
DELETE FROM budget_overrides WHERE category_id = sqlc.arg(category_id) AND month = sqlc.arg(month);

-- Every transaction dated in [from_date, to_date], removed ones included (they
-- classify as excluded). For reports; callers compute each one's flow.
-- name: ListTransactionsInRange :many
SELECT * FROM transactions
WHERE date >= sqlc.arg(from_date) AND date <= sqlc.arg(to_date)
ORDER BY date, id;

-- The first day any transaction is dated ('' when there are none): averages
-- only count months the data covers.
-- name: FirstTransactionDate :one
SELECT CAST(COALESCE(MIN(date), '') AS TEXT) AS first_date FROM transactions WHERE removed_at IS NULL;
