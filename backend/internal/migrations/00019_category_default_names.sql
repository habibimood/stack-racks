-- +goose Up
-- Built-in categories can be renamed (owner decision, 2026-11-25). default_name
-- keeps the original name so the owner can reset it; NULL for custom
-- categories. Bank matching uses plaid_primary/plaid_detailed, never the name.
ALTER TABLE categories ADD COLUMN default_name TEXT;

UPDATE categories SET default_name = name WHERE custom = 0;

-- +goose Down
-- Intentionally not provided: forward-only.
