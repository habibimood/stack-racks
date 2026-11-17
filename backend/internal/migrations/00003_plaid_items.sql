-- +goose Up
-- One row per Plaid Item (a login at one institution). The access token is
-- stored only as AES-256-GCM ciphertext; it is never returned by the API.
CREATE TABLE plaid_items (
    id                   INTEGER PRIMARY KEY,
    plaid_item_id        TEXT    NOT NULL UNIQUE,
    access_token_enc     BLOB    NOT NULL,
    institution_id       TEXT,
    institution_name     TEXT,
    transactions_cursor  TEXT,
    status               TEXT    NOT NULL DEFAULT 'ok' CHECK (status IN ('ok', 'login_required', 'error')),
    last_error_code      TEXT,
    last_synced_at       TEXT,
    created_at           TEXT    NOT NULL,
    updated_at           TEXT    NOT NULL
) STRICT;

-- At most one Item per institution: each Item is billed separately.
CREATE UNIQUE INDEX plaid_items_institution ON plaid_items (institution_id) WHERE institution_id IS NOT NULL;

-- Plaid-linked accounts. Balances are cents, signed per docs/data-model.md
-- (credit and loan balances owed are negative).
ALTER TABLE accounts ADD COLUMN plaid_item_id INTEGER REFERENCES plaid_items (id);
ALTER TABLE accounts ADD COLUMN plaid_account_id TEXT;
ALTER TABLE accounts ADD COLUMN mask TEXT;
ALTER TABLE accounts ADD COLUMN current_balance_cents INTEGER;
ALTER TABLE accounts ADD COLUMN available_balance_cents INTEGER;
ALTER TABLE accounts ADD COLUMN credit_limit_cents INTEGER;
ALTER TABLE accounts ADD COLUMN balance_updated_at TEXT;

CREATE UNIQUE INDEX accounts_plaid_account_id ON accounts (plaid_account_id) WHERE plaid_account_id IS NOT NULL;
CREATE INDEX accounts_plaid_item_id ON accounts (plaid_item_id);

-- +goose Down
-- Intentionally not provided: would destroy linked-account data and tokens.
