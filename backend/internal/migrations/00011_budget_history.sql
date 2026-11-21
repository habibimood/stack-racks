-- +goose Up
-- Recurring budgets take effect from a month, so changing one does not rewrite
-- past months (owner decision, 2026-11-20). A category's recurring budget for
-- month M is the row with the latest from_month <= M; a NULL amount means the
-- recurring budget was removed from that month on. One-month overrides
-- (budget_overrides) are unchanged and still win.
--
-- '0000-01' means "since the beginning": a category's first recurring budget
-- also applies to past months, so past-month reports have something to compare
-- against.
CREATE TABLE budget_default_history (
    category_id  INTEGER NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    from_month   TEXT    NOT NULL CHECK (from_month GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
    amount_cents INTEGER CHECK (amount_cents IS NULL OR amount_cents >= 0),
    updated_at   TEXT    NOT NULL,
    PRIMARY KEY (category_id, from_month)
) STRICT;

INSERT INTO budget_default_history (category_id, from_month, amount_cents, updated_at)
SELECT category_id, '0000-01', amount_cents, updated_at FROM budget_defaults;

DROP TABLE budget_defaults;

-- +goose Down
-- Intentionally not provided: forward-only (would delete the owner's budgets).
