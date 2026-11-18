-- +goose Up
-- Categories are Plaid's personal finance category (PFC v2) primaries only.
-- Detailed categories are stored on each transaction but are not selectable.
CREATE TABLE categories (
    id            INTEGER PRIMARY KEY,
    name          TEXT    NOT NULL UNIQUE CHECK (trim(name) <> ''),
    plaid_primary TEXT    UNIQUE,
    created_at    TEXT    NOT NULL
) STRICT;

INSERT INTO categories (name, plaid_primary, created_at) VALUES
    ('Income',                  'INCOME',                    strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Loan Disbursements',      'LOAN_DISBURSEMENTS',        strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Loan Payments',           'LOAN_PAYMENTS',             strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Transfer In',             'TRANSFER_IN',               strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Transfer Out',            'TRANSFER_OUT',              strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Bank Fees',               'BANK_FEES',                 strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Entertainment',           'ENTERTAINMENT',             strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Food & Drink',            'FOOD_AND_DRINK',            strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('General Merchandise',     'GENERAL_MERCHANDISE',       strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Home Improvement',        'HOME_IMPROVEMENT',          strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Medical',                 'MEDICAL',                   strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Personal Care',           'PERSONAL_CARE',             strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('General Services',        'GENERAL_SERVICES',          strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Government & Non-Profit', 'GOVERNMENT_AND_NON_PROFIT', strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Transportation',          'TRANSPORTATION',            strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Travel',                  'TRAVEL',                    strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Rent & Utilities',        'RENT_AND_UTILITIES',        strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('Other',                   'OTHER',                     strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- Transactions from every source (Plaid now, CSV later) share this table and
-- one ingestion path. Bank fields are overwritten on re-sync; the user fields
-- (category_id, display_name, notes, hidden) never are.
-- amount_cents: negative = money out of the account, positive = money in.
CREATE TABLE transactions (
    id                      INTEGER PRIMARY KEY,
    account_id              INTEGER NOT NULL REFERENCES accounts (id),
    source                  TEXT    NOT NULL CHECK (source IN ('plaid', 'csv')),
    external_id             TEXT    NOT NULL,
    date                    TEXT    NOT NULL,
    authorized_date         TEXT,
    amount_cents            INTEGER NOT NULL,
    description             TEXT    NOT NULL,
    merchant_name           TEXT,
    merchant_logo_url       TEXT,
    pending                 INTEGER NOT NULL DEFAULT 0 CHECK (pending IN (0, 1)),
    pending_external_id     TEXT,
    plaid_category_primary  TEXT,
    plaid_category_detailed TEXT,
    bank_category_id        INTEGER REFERENCES categories (id),
    -- User-editable fields.
    category_id             INTEGER REFERENCES categories (id),
    display_name            TEXT,
    notes                   TEXT,
    hidden                  INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    -- Set when the bank withdraws the transaction (cancelled pending charge,
    -- corrected duplicate). Kept for history, excluded from lists and reports.
    removed_at              TEXT,
    created_at              TEXT    NOT NULL,
    updated_at              TEXT    NOT NULL,
    UNIQUE (source, external_id)
) STRICT;

CREATE INDEX transactions_date ON transactions (date DESC, id DESC);
CREATE INDEX transactions_account_date ON transactions (account_id, date DESC, id DESC);
CREATE INDEX transactions_pending_external ON transactions (source, pending_external_id) WHERE pending_external_id IS NOT NULL;

-- +goose Down
-- Intentionally not provided: would destroy transaction history and user edits.
