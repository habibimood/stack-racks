-- name: ListCategories :many
SELECT * FROM categories ORDER BY name COLLATE NOCASE;

-- name: GetTransactionByExternalID :one
SELECT * FROM transactions WHERE source = sqlc.arg(source) AND external_id = sqlc.arg(external_id);

-- name: InsertTransaction :one
INSERT INTO transactions (
    account_id, source, external_id, date, authorized_date, amount_cents, description,
    merchant_name, merchant_logo_url, pending, pending_external_id,
    plaid_category_primary, plaid_category_detailed, bank_category_id,
    category_id, display_name, notes, hidden, created_at, updated_at
) VALUES (
    sqlc.arg(account_id), sqlc.arg(source), sqlc.arg(external_id), sqlc.arg(date), sqlc.narg(authorized_date),
    sqlc.arg(amount_cents), sqlc.arg(description), sqlc.narg(merchant_name), sqlc.narg(merchant_logo_url),
    sqlc.arg(pending), sqlc.narg(pending_external_id), sqlc.narg(plaid_category_primary),
    sqlc.narg(plaid_category_detailed), sqlc.narg(bank_category_id), sqlc.narg(category_id),
    sqlc.narg(display_name), sqlc.narg(notes), sqlc.arg(hidden), sqlc.arg(now), sqlc.arg(now)
)
RETURNING id;

-- Bank-side refresh. Never touches category_id, display_name, notes, hidden.
-- name: UpdateTransactionFromBank :exec
UPDATE transactions
SET account_id              = sqlc.arg(account_id),
    date                    = sqlc.arg(date),
    authorized_date         = sqlc.narg(authorized_date),
    amount_cents            = sqlc.arg(amount_cents),
    description             = sqlc.arg(description),
    merchant_name           = sqlc.narg(merchant_name),
    merchant_logo_url       = sqlc.narg(merchant_logo_url),
    pending                 = sqlc.arg(pending),
    pending_external_id     = sqlc.narg(pending_external_id),
    plaid_category_primary  = sqlc.narg(plaid_category_primary),
    plaid_category_detailed = sqlc.narg(plaid_category_detailed),
    bank_category_id        = sqlc.narg(bank_category_id),
    removed_at              = NULL,
    updated_at              = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: MarkTransactionRemoved :execrows
UPDATE transactions
SET removed_at = COALESCE(removed_at, sqlc.arg(now)),
    updated_at = sqlc.arg(now)
WHERE source = sqlc.arg(source) AND external_id = sqlc.arg(external_id);

-- name: GetTransaction :one
SELECT * FROM transactions WHERE id = sqlc.arg(id);

-- Newest first, keyset-paginated on (date, id). Removed transactions are
-- excluded unless include_removed; hidden ones unless include_hidden.
-- name: ListTransactions :many
SELECT * FROM transactions
WHERE (sqlc.narg(account_id) IS NULL OR account_id = sqlc.narg(account_id))
  AND (sqlc.narg(from_date) IS NULL OR date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date) IS NULL OR date <= sqlc.narg(to_date))
  AND (sqlc.narg(category_id) IS NULL OR COALESCE(category_id, bank_category_id) = sqlc.narg(category_id))
  AND (sqlc.arg(include_hidden) = 1 OR hidden = 0)
  AND (sqlc.arg(include_removed) = 1 OR removed_at IS NULL)
  AND (sqlc.narg(before_date) IS NULL
       OR date < sqlc.narg(before_date)
       OR (date = sqlc.narg(before_date) AND id < sqlc.narg(before_id)))
ORDER BY date DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: UpdateTransactionUserFields :exec
UPDATE transactions
SET category_id  = sqlc.narg(category_id),
    display_name = sqlc.narg(display_name),
    notes        = sqlc.narg(notes),
    hidden       = sqlc.arg(hidden),
    updated_at   = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SetPlaidItemSynced :exec
UPDATE plaid_items
SET transactions_cursor = sqlc.narg(transactions_cursor),
    status              = 'ok',
    last_error_code     = NULL,
    last_synced_at      = sqlc.arg(now),
    updated_at          = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SetPlaidItemError :exec
UPDATE plaid_items
SET status          = sqlc.arg(status),
    last_error_code = sqlc.narg(last_error_code),
    updated_at      = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ListPlaidItemsDueForSync :many
SELECT id FROM plaid_items
WHERE status <> 'login_required'
  AND (last_synced_at IS NULL OR last_synced_at <= sqlc.arg(synced_before))
ORDER BY id;
