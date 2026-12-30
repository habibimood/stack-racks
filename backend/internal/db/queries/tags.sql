-- Removed transactions don't count: they are hidden everywhere.
-- name: ListTags :many
SELECT t.id, t.name, t.created_at, t.updated_at,
       (SELECT count(*) FROM transactions x WHERE x.tag_id = t.id AND x.removed_at IS NULL) AS transaction_count,
       (SELECT count(*) FROM cash_entries c WHERE c.tag_id = t.id) AS cash_entry_count
FROM tags t
ORDER BY t.name COLLATE NOCASE;

-- name: GetTag :one
SELECT * FROM tags WHERE id = sqlc.arg(id);

-- name: GetTagByName :one
SELECT * FROM tags WHERE name = sqlc.arg(name) COLLATE NOCASE;

-- name: TagNameTaken :one
SELECT EXISTS (
    SELECT 1 FROM tags WHERE name = sqlc.arg(name) COLLATE NOCASE AND id <> sqlc.arg(exclude_id)
) AS taken;

-- name: InsertTag :one
INSERT INTO tags (name, created_at, updated_at)
VALUES (sqlc.arg(name), sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: RenameTag :exec
UPDATE tags SET name = sqlc.arg(name), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- Untagging is explicit (not left to ON DELETE SET NULL) so updated_at moves.
-- name: ClearTransactionsTag :exec
UPDATE transactions SET tag_id = NULL, updated_at = sqlc.arg(now) WHERE tag_id = sqlc.arg(tag_id);

-- name: DeleteTagCashEntries :exec
DELETE FROM cash_entries WHERE tag_id = sqlc.arg(tag_id);

-- name: DeleteTag :exec
DELETE FROM tags WHERE id = sqlc.arg(id);

-- name: SetTransactionTag :exec
UPDATE transactions SET tag_id = sqlc.narg(tag_id), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- A tag's transactions for its report, oldest first. Removed and hidden ones
-- are left out, as in every report.
-- name: ListTagTransactions :many
SELECT * FROM transactions
WHERE tag_id = sqlc.arg(tag_id) AND removed_at IS NULL AND hidden = 0
ORDER BY date, id;

-- name: ListCashEntries :many
SELECT * FROM cash_entries WHERE tag_id = sqlc.arg(tag_id) ORDER BY date, id;

-- name: GetCashEntry :one
SELECT * FROM cash_entries WHERE id = sqlc.arg(id);

-- A cash entry belongs to a tag or (a cash line) to a withdrawal, never both.
-- name: InsertCashEntry :one
INSERT INTO cash_entries (tag_id, withdrawal_id, category_id, date, amount_cents, description, notes, created_at, updated_at)
VALUES (sqlc.narg(tag_id), sqlc.narg(withdrawal_id), sqlc.narg(category_id), sqlc.arg(date), sqlc.arg(amount_cents),
        sqlc.arg(description), sqlc.narg(notes), sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: UpdateCashEntry :exec
UPDATE cash_entries
SET date         = sqlc.arg(date),
    amount_cents = sqlc.arg(amount_cents),
    description  = sqlc.arg(description),
    notes        = sqlc.narg(notes),
    category_id  = sqlc.narg(category_id),
    updated_at   = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- A withdrawal's cash lines, in the order they fill it.
-- name: ListWithdrawalCashEntries :many
SELECT * FROM cash_entries WHERE withdrawal_id = sqlc.arg(withdrawal_id) ORDER BY date, id;

-- Every cash line, grouped by withdrawal, in the order they fill it.
-- name: ListCashLines :many
SELECT * FROM cash_entries WHERE withdrawal_id IS NOT NULL ORDER BY withdrawal_id, date, id;

-- A posted transaction replaces a pending one: its cash lines move with it.
-- name: RepointCashLines :exec
UPDATE cash_entries SET withdrawal_id = sqlc.arg(new_id), updated_at = sqlc.arg(now)
WHERE withdrawal_id = sqlc.arg(old_id);

-- name: DeleteCashEntry :execrows
DELETE FROM cash_entries WHERE id = sqlc.arg(id);

-- name: ListTagNames :many
SELECT id, name FROM tags;
