-- +goose Up
-- The owner's name for the dashboard greeting ("Hello, Sam!"). Empty = not set: the
-- greeting has no name. Single user, so it lives in the one settings row.
ALTER TABLE settings ADD COLUMN display_name TEXT NOT NULL DEFAULT ''
    CHECK (length(display_name) <= 40);

-- +goose Down
-- Intentionally not provided: forward-only.
