-- +goose Up
-- Monthly budgets per expense category. The default applies to every month;
-- an override replaces it for one month. No rollover: each month stands alone.
-- Budgets belong to their category and are deleted with it (custom categories).
CREATE TABLE budget_defaults (
    category_id  INTEGER PRIMARY KEY REFERENCES categories (id) ON DELETE CASCADE,
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    updated_at   TEXT    NOT NULL
) STRICT;

CREATE TABLE budget_overrides (
    category_id  INTEGER NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    month        TEXT    NOT NULL CHECK (month GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    updated_at   TEXT    NOT NULL,
    PRIMARY KEY (category_id, month)
) STRICT;

-- +goose Down
-- Intentionally not provided: forward-only (would delete the owner's budgets).
