-- +goose Up
-- Cash lines on a withdrawal (owner decisions, 2026-12-30, issue #62). A cash
-- entry now belongs either to a tag (as before: it counts only in that tag's
-- report) or to a withdrawal from checking or savings (a cash line: it counts
-- in reports in its category, in the withdrawal's month, and that much of the
-- withdrawal stops counting in its own category). A cash line needs a
-- category and follows the withdrawal's tag, so it has no tag of its own. Any
-- entry may have a category. How much of a line counts is worked out when
-- transactions are read (package transactions).
--
-- SQLite can't drop NOT NULL from tag_id, so the table is rebuilt; every
-- existing entry is kept as a tag entry.
CREATE TABLE cash_entries_new (
    id            INTEGER PRIMARY KEY,
    tag_id        INTEGER REFERENCES tags (id) ON DELETE CASCADE,
    withdrawal_id INTEGER REFERENCES transactions (id),
    category_id   INTEGER REFERENCES categories (id),
    date          TEXT    NOT NULL,
    amount_cents  INTEGER NOT NULL CHECK (amount_cents > 0),
    description   TEXT    NOT NULL CHECK (length(description) BETWEEN 1 AND 100),
    notes         TEXT,
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL,
    CHECK ((tag_id IS NULL) <> (withdrawal_id IS NULL)),
    CHECK (withdrawal_id IS NULL OR category_id IS NOT NULL)
) STRICT;

INSERT INTO cash_entries_new (id, tag_id, date, amount_cents, description, notes, created_at, updated_at)
SELECT id, tag_id, date, amount_cents, description, notes, created_at, updated_at FROM cash_entries;

DROP TABLE cash_entries;
ALTER TABLE cash_entries_new RENAME TO cash_entries;

CREATE INDEX cash_entries_tag_date ON cash_entries (tag_id, date DESC, id DESC) WHERE tag_id IS NOT NULL;
CREATE INDEX cash_entries_withdrawal ON cash_entries (withdrawal_id, date, id) WHERE withdrawal_id IS NOT NULL;
CREATE INDEX cash_entries_category ON cash_entries (category_id) WHERE category_id IS NOT NULL;

-- +goose Down
-- Intentionally not provided: migrations are forward-only.
