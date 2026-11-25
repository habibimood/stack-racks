-- +goose Up
-- Tags (owner decision, 2026-11-25): an optional label on a transaction, like
-- "New York Trip", at most one per transaction. Created on the fly when the
-- owner types a new name; renamed or deleted on the Categories page. Names are
-- unique ignoring case.
CREATE TABLE tags (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL CHECK (length(name) BETWEEN 1 AND 50),
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
) STRICT;

CREATE UNIQUE INDEX tags_name ON tags (name COLLATE NOCASE);

-- A user-editable field, like category_id. Deleting a tag clears it here.
ALTER TABLE transactions ADD COLUMN tag_id INTEGER REFERENCES tags (id) ON DELETE SET NULL;

CREATE INDEX transactions_tag ON transactions (tag_id) WHERE tag_id IS NOT NULL;

-- Cash spending entered by hand for a tag's report. Cash entries exist only
-- there: budgets, monthly reports, insights and the dashboard never read this
-- table, so cash never mixes with bank transactions. amount_cents is the
-- amount spent (positive). Deleting a tag deletes its cash entries.
CREATE TABLE cash_entries (
    id           INTEGER PRIMARY KEY,
    tag_id       INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    date         TEXT    NOT NULL,
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    description  TEXT    NOT NULL CHECK (length(description) BETWEEN 1 AND 100),
    notes        TEXT,
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
) STRICT;

CREATE INDEX cash_entries_tag_date ON cash_entries (tag_id, date DESC, id DESC);

-- +goose Down
-- Intentionally not provided: migrations are forward-only.
