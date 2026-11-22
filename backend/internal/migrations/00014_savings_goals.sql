-- +goose Up
-- Savings goals (owner, 2026-11-21): named targets funded by the balance of
-- the linked savings account(s). The balance fills completed goals first (their
-- money stays set aside), then open goals in priority order. A goal is
-- completed (archived) automatically once it is fully funded.
CREATE TABLE savings_goals (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL CHECK (length(trim(name)) > 0 AND length(name) <= 100),
    target_cents INTEGER NOT NULL CHECK (target_cents > 0 AND target_cents <= 1000000000),
    -- Optional month to reach the target by (YYYY-MM).
    target_month TEXT CHECK (target_month IS NULL OR target_month GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
    -- Order among open goals: lower fills first.
    priority     INTEGER NOT NULL,
    completed_at TEXT,
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
) STRICT;

-- +goose Down
-- Intentionally not provided: forward-only.
