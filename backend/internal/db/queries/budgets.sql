-- name: ListBudgetDefaults :many
SELECT category_id, amount_cents FROM budget_defaults;

-- name: ListBudgetOverrides :many
SELECT category_id, amount_cents FROM budget_overrides WHERE month = sqlc.arg(month);

-- name: UpsertBudgetDefault :exec
INSERT INTO budget_defaults (category_id, amount_cents, updated_at)
VALUES (sqlc.arg(category_id), sqlc.arg(amount_cents), sqlc.arg(now))
ON CONFLICT (category_id) DO UPDATE
SET amount_cents = excluded.amount_cents,
    updated_at   = excluded.updated_at;

-- name: DeleteBudgetDefault :execrows
DELETE FROM budget_defaults WHERE category_id = sqlc.arg(category_id);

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
