-- +goose Up
-- Money is INTEGER cents (STRICT enforces the type). Dates are YYYY-MM-DD,
-- timestamps RFC 3339 UTC. Liability accounts carry negative balances.
CREATE TABLE accounts (
    id                    INTEGER PRIMARY KEY,
    name                  TEXT    NOT NULL CHECK (length(trim(name)) > 0),
    type                  TEXT    NOT NULL CHECK (type IN ('checking', 'savings', 'credit_card', 'cash', 'investment', 'loan', 'other')),
    institution           TEXT,
    opening_balance_cents INTEGER NOT NULL DEFAULT 0,
    opening_balance_date  TEXT,
    archived_at           TEXT,
    created_at            TEXT    NOT NULL,
    updated_at            TEXT    NOT NULL,
    CHECK (opening_balance_cents = 0 OR opening_balance_date IS NOT NULL)
) STRICT;

-- +goose Down
-- Intentionally not provided: dropping this table would destroy account data.
