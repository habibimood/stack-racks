-- name: CreateAccount :one
INSERT INTO accounts (
    name, type, institution, opening_balance_cents, opening_balance_date, created_at, updated_at
) VALUES (
    sqlc.arg(name), sqlc.arg(type), sqlc.narg(institution), sqlc.arg(opening_balance_cents),
    sqlc.narg(opening_balance_date), sqlc.arg(now), sqlc.arg(now)
)
RETURNING *;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = sqlc.arg(id);

-- name: ListActiveAccounts :many
SELECT * FROM accounts WHERE archived_at IS NULL ORDER BY name COLLATE NOCASE, id;

-- name: ListAllAccounts :many
SELECT * FROM accounts ORDER BY name COLLATE NOCASE, id;

-- name: UpdateAccount :one
UPDATE accounts
SET name                  = sqlc.arg(name),
    type                  = sqlc.arg(type),
    institution           = sqlc.narg(institution),
    opening_balance_cents = sqlc.arg(opening_balance_cents),
    opening_balance_date  = sqlc.narg(opening_balance_date),
    archived_at           = sqlc.narg(archived_at),
    color                 = sqlc.narg(color),
    updated_at            = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
RETURNING *;
