-- +goose Up
-- Which Plaid environment an Item belongs to. Sandbox and Production tokens
-- are not interchangeable, so the server refuses to start when the database
-- holds Items from a different environment than PF_PLAID_ENV. Every Item
-- created before this migration came from the Sandbox.
ALTER TABLE plaid_items ADD COLUMN plaid_env TEXT NOT NULL DEFAULT 'sandbox'
    CHECK (plaid_env IN ('sandbox', 'production'));

-- Plaid Hosted Link sessions. The user opens hosted_link_url in a browser and
-- logs into the bank on Plaid's page; the server then asks Plaid for the
-- result (/link/token/get). No webhooks, no public redirect URL.
--   mode 'add'    - links a new institution; plaid_item_id is set on success
--   mode 'update' - re-login for an existing Item (ITEM_LOGIN_REQUIRED)
CREATE TABLE plaid_link_sessions (
    id              INTEGER PRIMARY KEY,
    link_token      TEXT    NOT NULL UNIQUE,
    hosted_link_url TEXT    NOT NULL,
    mode            TEXT    NOT NULL CHECK (mode IN ('add', 'update')),
    plaid_item_id   INTEGER REFERENCES plaid_items (id) ON DELETE SET NULL,
    status          TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'failed', 'expired')),
    error_code      TEXT,
    expires_at      TEXT    NOT NULL,
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL
) STRICT;

-- +goose Down
-- Intentionally not provided: forward-only.
