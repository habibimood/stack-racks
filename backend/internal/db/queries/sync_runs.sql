-- name: InsertSyncRun :exec
INSERT INTO sync_runs (synced_at, manual, bank_count, posted_count)
VALUES (sqlc.arg(synced_at), sqlc.arg(manual), sqlc.arg(bank_count), sqlc.arg(posted_count));

-- name: ListSyncRunsSince :many
SELECT id, synced_at, manual, bank_count, posted_count
FROM sync_runs
WHERE synced_at >= sqlc.arg(since)
ORDER BY synced_at, id;
