-- +goose Up
-- Accounts get an owner-chosen chart color (lowercase #rrggbb), used by the
-- spend-by-account chart. NULL means "not chosen": the server then picks one
-- from a fixed palette by account id, so new and bank-linked accounts need no
-- color at creation.
ALTER TABLE accounts ADD COLUMN color TEXT
    CHECK (color IS NULL OR (length(color) = 7 AND color GLOB '#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'));

-- The percent of a budget at which a category is flagged as nearly used up
-- (owner decision, 2026-11-20: one setting for every category). 100% and over
-- is always "reached".
ALTER TABLE settings ADD COLUMN budget_alert_percent INTEGER NOT NULL DEFAULT 80
    CHECK (budget_alert_percent BETWEEN 1 AND 99);

-- +goose Down
-- Intentionally not provided: forward-only.
