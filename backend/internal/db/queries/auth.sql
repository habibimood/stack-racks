-- name: GetPasswordHash :one
SELECT password_hash FROM user_credentials WHERE id = 1;

-- name: UpsertPasswordHash :exec
INSERT INTO user_credentials (id, password_hash, updated_at)
VALUES (1, sqlc.arg(password_hash), sqlc.arg(updated_at))
ON CONFLICT (id) DO UPDATE
SET password_hash = excluded.password_hash,
    updated_at    = excluded.updated_at;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, created_at, expires_at, last_used_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(created_at), sqlc.arg(expires_at), sqlc.arg(created_at));

-- name: GetActiveSession :one
SELECT * FROM sessions
WHERE token_hash = sqlc.arg(token_hash) AND expires_at > sqlc.arg(now);

-- name: TouchSession :exec
UPDATE sessions SET last_used_at = sqlc.arg(last_used_at) WHERE id = sqlc.arg(id);

-- name: DeleteSessionByTokenHash :exec
DELETE FROM sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= sqlc.arg(now);

-- name: DeleteAllSessions :exec
DELETE FROM sessions;
