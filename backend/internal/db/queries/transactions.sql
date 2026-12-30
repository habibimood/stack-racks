-- name: ListCategories :many
SELECT * FROM categories ORDER BY name COLLATE NOCASE;

-- name: GetTransactionByExternalID :one
SELECT * FROM transactions WHERE source = sqlc.arg(source) AND external_id = sqlc.arg(external_id);

-- name: InsertTransaction :one
INSERT INTO transactions (
    account_id, source, external_id, date, authorized_date, amount_cents, description,
    merchant_name, merchant_logo_url, pending, pending_external_id,
    plaid_category_primary, plaid_category_detailed, bank_category_id,
    category_id, display_name, notes, hidden, tag_id, payback_for_id, payback_tag, match_key, created_at, updated_at
) VALUES (
    sqlc.arg(account_id), sqlc.arg(source), sqlc.arg(external_id), sqlc.arg(date), sqlc.narg(authorized_date),
    sqlc.arg(amount_cents), sqlc.arg(description), sqlc.narg(merchant_name), sqlc.narg(merchant_logo_url),
    sqlc.arg(pending), sqlc.narg(pending_external_id), sqlc.narg(plaid_category_primary),
    sqlc.narg(plaid_category_detailed), sqlc.narg(bank_category_id), sqlc.narg(category_id),
    sqlc.narg(display_name), sqlc.narg(notes), sqlc.arg(hidden), sqlc.narg(tag_id),
    sqlc.narg(payback_for_id), sqlc.arg(payback_tag), sqlc.arg(match_key), sqlc.arg(now), sqlc.arg(now)
)
RETURNING id;

-- Bank-side refresh. Never touches category_id, display_name, notes, hidden, tag_id,
-- payback_for_id, payback_tag.
-- rule_category_id is refreshed afterwards by rules.Apply.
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
    match_key               = sqlc.arg(match_key),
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
  AND (sqlc.narg(category_id) IS NULL OR COALESCE(category_id, rule_category_id, bank_category_id) =sqlc.narg(category_id))
  AND (sqlc.narg(tag_id) IS NULL OR tag_id = sqlc.narg(tag_id))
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
    tag_id         = sqlc.narg(tag_id),
    payback_for_id = sqlc.narg(payback_for_id),
    payback_tag    = sqlc.arg(payback_tag),
    updated_at     = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- Transactions that may take part in transfer matching: every currently
-- matched one (to re-check the pair) plus every posted, non-removed one whose
-- effective category is a transfer or a loan payment.
-- name: ListTransferCandidates :many
SELECT t.id, t.account_id, t.date, t.amount_cents, t.pending, t.removed_at, t.transfer_match_id,
       a.type AS account_type,
       c.kind AS category_kind,
       c.plaid_primary AS category_plaid_primary
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN categories c ON c.id = COALESCE(t.category_id, t.rule_category_id, t.bank_category_id)
WHERE t.transfer_match_id IS NOT NULL
   OR (t.removed_at IS NULL AND t.pending = 0
       AND (c.kind = 'transfer' OR c.plaid_primary = 'LOAN_PAYMENTS'))
ORDER BY t.date, t.id;

-- name: SetTransferMatch :exec
UPDATE transactions
SET transfer_match_id = sqlc.narg(transfer_match_id),
    updated_at        = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ListTransactionAccounts :many
SELECT id, account_id FROM transactions WHERE id IN (sqlc.slice(ids));

-- name: ListAccountTypes :many
SELECT id, type FROM accounts;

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

-- Every transaction marked as a payback (for a purchase or for its tag).
-- name: ListPaybacks :many
SELECT * FROM transactions
WHERE payback_for_id IS NOT NULL OR payback_tag = 1
ORDER BY date, id;

-- name: ListTransactionsByIDs :many
SELECT * FROM transactions WHERE id IN (sqlc.slice(ids));

-- A posted transaction replacing a pending one takes over the paybacks
-- pointing at the pending one.
-- name: RepointPaybacks :exec
UPDATE transactions
SET payback_for_id = sqlc.arg(new_id),
    updated_at     = sqlc.arg(now)
WHERE payback_for_id = sqlc.arg(old_id);

-- Money out between two dates, newest first: the purchases a payback can be
-- for (filtered further by flow in Go).
-- name: ListPaybackTargetCandidates :many
SELECT * FROM transactions
WHERE amount_cents < 0 AND removed_at IS NULL AND hidden = 0
  AND date >= sqlc.arg(from_date) AND date <= sqlc.arg(to_date)
ORDER BY date DESC, id DESC
LIMIT sqlc.arg(row_limit);
