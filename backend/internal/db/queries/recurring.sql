-- name: ListRecurringDismissals :many
SELECT * FROM recurring_dismissals ORDER BY dismissed_at DESC, merchant_key;

-- name: InsertRecurringDismissal :exec
INSERT INTO recurring_dismissals (merchant_key, name, dismissed_at)
VALUES (sqlc.arg(merchant_key), sqlc.arg(name), sqlc.arg(now))
ON CONFLICT (merchant_key) DO NOTHING;

-- name: DeleteRecurringDismissal :execrows
DELETE FROM recurring_dismissals WHERE merchant_key = sqlc.arg(merchant_key);
