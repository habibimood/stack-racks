-- +goose Up
-- Recurring payments (owner, 2026-11-22) are detected from transactions, not
-- stored. This table only remembers the merchants the owner marked "not a
-- bill", so they stay hidden after later syncs.
CREATE TABLE recurring_dismissals (
    -- The merchant key from package rules (the merchant, else the cleaned
    -- bank description).
    merchant_key TEXT PRIMARY KEY,
    -- The bill's name when it was dismissed, to list it for undoing.
    name         TEXT NOT NULL,
    dismissed_at TEXT NOT NULL
) STRICT;

-- +goose Down
-- Intentionally not provided: forward-only.
