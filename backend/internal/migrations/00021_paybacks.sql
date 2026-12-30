-- +goose Up
-- Paybacks (owner decision, 2026-12-30, issue #62): money received from a
-- person (Zelle, Venmo) can be marked as paying back one purchase
-- (payback_for_id) or the transaction's own tag (payback_tag = 1), never both.
-- Both are user-editable fields like category_id. How much of a payback
-- applies is worked out when transactions are read (package transactions), so
-- nothing else is stored.
ALTER TABLE transactions ADD COLUMN payback_for_id INTEGER REFERENCES transactions (id);
ALTER TABLE transactions ADD COLUMN payback_tag INTEGER NOT NULL DEFAULT 0 CHECK (payback_tag IN (0, 1));

CREATE INDEX transactions_payback_for ON transactions (payback_for_id) WHERE payback_for_id IS NOT NULL;

-- +goose Down
-- Intentionally not provided: migrations are forward-only.
