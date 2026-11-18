-- name: CreatePlaidItem :one
INSERT INTO plaid_items (plaid_item_id, access_token_enc, institution_id, institution_name, plaid_env, created_at, updated_at)
VALUES (sqlc.arg(plaid_item_id), sqlc.arg(access_token_enc), sqlc.narg(institution_id), sqlc.narg(institution_name), sqlc.arg(plaid_env), sqlc.arg(now), sqlc.arg(now))
RETURNING *;

-- name: CountPlaidItemsOutsideEnv :one
SELECT count(*) FROM plaid_items WHERE plaid_env <> sqlc.arg(plaid_env);

-- name: CreateLinkSession :one
INSERT INTO plaid_link_sessions (link_token, hosted_link_url, mode, plaid_item_id, expires_at, created_at, updated_at)
VALUES (sqlc.arg(link_token), sqlc.arg(hosted_link_url), sqlc.arg(mode), sqlc.narg(plaid_item_id), sqlc.arg(expires_at), sqlc.arg(now), sqlc.arg(now))
RETURNING *;

-- name: GetLinkSession :one
SELECT * FROM plaid_link_sessions WHERE id = sqlc.arg(id);

-- name: FinishLinkSession :exec
UPDATE plaid_link_sessions
SET status        = sqlc.arg(status),
    error_code    = sqlc.narg(error_code),
    plaid_item_id = COALESCE(sqlc.narg(plaid_item_id), plaid_item_id),
    updated_at    = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: GetPlaidItem :one
SELECT * FROM plaid_items WHERE id = sqlc.arg(id);

-- name: GetPlaidItemByInstitution :one
SELECT * FROM plaid_items WHERE institution_id = sqlc.arg(institution_id);

-- name: ListPlaidItemsWithAccountCounts :many
SELECT p.id, p.institution_id, p.institution_name, p.status, p.last_error_code, p.last_synced_at, p.created_at,
       (SELECT count(*) FROM accounts a WHERE a.plaid_item_id = p.id) AS account_count
FROM plaid_items p
ORDER BY p.institution_name COLLATE NOCASE, p.id;

-- name: DeletePlaidItem :exec
DELETE FROM plaid_items WHERE id = sqlc.arg(id);

-- name: GetAccountByPlaidAccountID :one
SELECT * FROM accounts WHERE plaid_account_id = sqlc.arg(plaid_account_id);

-- name: CreatePlaidAccount :one
INSERT INTO accounts (
    name, type, institution, opening_balance_cents, plaid_item_id, plaid_account_id, mask,
    current_balance_cents, available_balance_cents, credit_limit_cents, balance_updated_at, created_at, updated_at
) VALUES (
    sqlc.arg(name), sqlc.arg(type), sqlc.narg(institution), 0, sqlc.arg(plaid_item_id), sqlc.arg(plaid_account_id), sqlc.narg(mask),
    sqlc.narg(current_balance_cents), sqlc.narg(available_balance_cents), sqlc.narg(credit_limit_cents), sqlc.arg(now), sqlc.arg(now), sqlc.arg(now)
)
RETURNING *;

-- name: UpdatePlaidAccountBalances :exec
UPDATE accounts
SET mask                    = sqlc.narg(mask),
    current_balance_cents   = sqlc.narg(current_balance_cents),
    available_balance_cents = sqlc.narg(available_balance_cents),
    credit_limit_cents      = sqlc.narg(credit_limit_cents),
    balance_updated_at      = sqlc.arg(now),
    updated_at              = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: UnlinkAndArchiveItemAccounts :exec
UPDATE accounts
SET plaid_item_id = NULL,
    archived_at   = COALESCE(archived_at, sqlc.arg(now)),
    updated_at    = sqlc.arg(now)
WHERE plaid_item_id = sqlc.arg(plaid_item_id);
