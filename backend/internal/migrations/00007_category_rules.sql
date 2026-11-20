-- +goose Up
-- Custom categories: created by the owner, selectable like the built-in ones.
-- Built-in categories (Plaid primaries and Credit Card Payment) keep custom = 0
-- and cannot be renamed or deleted.
ALTER TABLE categories ADD COLUMN custom INTEGER NOT NULL DEFAULT 0 CHECK (custom IN (0, 1));

-- Merchant rules: "transactions from this merchant go in this category".
-- match_key is the normalized merchant (or cleaned bank description), computed
-- in Go by package rules. label is the human-readable merchant for display.
CREATE TABLE category_rules (
    id          INTEGER PRIMARY KEY,
    match_key   TEXT    NOT NULL UNIQUE CHECK (match_key <> ''),
    label       TEXT    NOT NULL,
    category_id INTEGER NOT NULL REFERENCES categories (id),
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL
) STRICT;

-- match_key: the transaction's merchant key ('' when there is nothing to match
-- on; NULL until computed, which package rules backfills).
-- rule_category_id: the category from the matching rule, maintained by the
-- server. Effective category = category_id (manual) > rule_category_id > bank_category_id.
ALTER TABLE transactions ADD COLUMN match_key TEXT;
ALTER TABLE transactions ADD COLUMN rule_category_id INTEGER REFERENCES categories (id);
CREATE INDEX transactions_match_key ON transactions (match_key);

-- +goose Down
-- Intentionally not provided: forward-only.
