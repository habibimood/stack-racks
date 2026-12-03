-- +goose Up
-- Sync runs (owner, 2026-12-03, issue #45): one row each time bank sync
-- finishes for at least one bank, scheduled (every PF_PLAID_SYNC_INTERVAL) or
-- manual (Sync now). The Android app is told about recent runs through
-- GET /alerts and notifies once per run. posted_count is how many transactions
-- newly posted in that run (pending ones are not counted until they post).
-- Only a count is kept: no transaction details.
CREATE TABLE sync_runs (
    id           INTEGER PRIMARY KEY,
    synced_at    TEXT    NOT NULL,
    manual       INTEGER NOT NULL CHECK (manual IN (0, 1)),
    bank_count   INTEGER NOT NULL CHECK (bank_count > 0),
    posted_count INTEGER NOT NULL CHECK (posted_count >= 0)
) STRICT;

CREATE INDEX sync_runs_synced_at ON sync_runs (synced_at);

-- +goose Down
-- Intentionally not provided: migrations are forward-only.
