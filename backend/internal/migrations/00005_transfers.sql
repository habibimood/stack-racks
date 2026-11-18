-- +goose Up
-- Category kind decides how a transaction counts in reports:
--   expense  - spending (positive amounts are refunds and offset it)
--   income   - income
--   transfer - money moving, not spending. Paired with its other side when
--              both accounts are linked (internal); unpaired ones on asset
--              accounts are money sent to / received from others (external).
ALTER TABLE categories ADD COLUMN kind TEXT NOT NULL DEFAULT 'expense'
    CHECK (kind IN ('expense', 'income', 'transfer'));

-- A Plaid detailed category that maps to its own category, overriding the
-- primary mapping (used for credit-card payments).
ALTER TABLE categories ADD COLUMN plaid_detailed TEXT;
CREATE UNIQUE INDEX categories_plaid_detailed ON categories (plaid_detailed) WHERE plaid_detailed IS NOT NULL;

UPDATE categories SET kind = 'income' WHERE plaid_primary = 'INCOME';
UPDATE categories SET kind = 'transfer' WHERE plaid_primary IN ('TRANSFER_IN', 'TRANSFER_OUT', 'LOAN_DISBURSEMENTS');
-- Loan Payments (car, mortgage, student loan) stay 'expense' by owner decision.

-- Plaid files card payments under LOAN_PAYMENTS; they are transfers, because
-- the card purchases themselves are the spending.
INSERT INTO categories (name, plaid_primary, plaid_detailed, kind, created_at) VALUES
    ('Credit Card Payment', NULL, 'LOAN_PAYMENTS_CREDIT_CARD_PAYMENT', 'transfer', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

UPDATE transactions
SET bank_category_id = (SELECT id FROM categories WHERE plaid_detailed = 'LOAN_PAYMENTS_CREDIT_CARD_PAYMENT')
WHERE plaid_category_detailed = 'LOAN_PAYMENTS_CREDIT_CARD_PAYMENT';

-- The other side of an internal transfer (e.g. the checking debit and the
-- card credit of a card payment). Set on both rows; maintained by the server.
ALTER TABLE transactions ADD COLUMN transfer_match_id INTEGER REFERENCES transactions (id);
CREATE INDEX transactions_transfer_match ON transactions (transfer_match_id) WHERE transfer_match_id IS NOT NULL;

-- +goose Down
-- Intentionally not provided: forward-only.
