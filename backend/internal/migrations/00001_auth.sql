-- +goose Up
-- Single-user app: exactly one credentials row (id = 1). No users table.
CREATE TABLE user_credentials (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    password_hash TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
) STRICT;

-- Only the SHA-256 of a session token is stored, never the token itself.
CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    token_hash   BLOB    NOT NULL UNIQUE,
    created_at   TEXT    NOT NULL,
    expires_at   TEXT    NOT NULL,
    last_used_at TEXT    NOT NULL
) STRICT;

CREATE INDEX sessions_expires_at ON sessions (expires_at);

-- +goose Down
-- Safe: losing these only forces a new set-password and re-login.
DROP TABLE sessions;
DROP TABLE user_credentials;
