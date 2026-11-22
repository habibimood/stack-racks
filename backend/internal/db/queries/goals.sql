-- Completed goals first (oldest completion first), then open goals by priority.
-- name: ListSavingsGoals :many
SELECT * FROM savings_goals
ORDER BY completed_at IS NULL, completed_at, priority, id;

-- name: GetSavingsGoal :one
SELECT * FROM savings_goals WHERE id = sqlc.arg(id);

-- A new goal goes last.
-- name: InsertSavingsGoal :one
INSERT INTO savings_goals (name, target_cents, target_month, priority, created_at, updated_at)
VALUES (sqlc.arg(name), sqlc.arg(target_cents), sqlc.arg(target_month),
        (SELECT coalesce(max(priority), 0) + 1 FROM savings_goals), sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: UpdateSavingsGoal :exec
UPDATE savings_goals
SET name = sqlc.arg(name),
    target_cents = sqlc.arg(target_cents),
    target_month = sqlc.arg(target_month),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SetSavingsGoalPriority :exec
UPDATE savings_goals SET priority = sqlc.arg(priority), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: CompleteSavingsGoal :exec
UPDATE savings_goals SET updated_at = sqlc.arg(now), completed_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND completed_at IS NULL;

-- name: DeleteSavingsGoal :execrows
DELETE FROM savings_goals WHERE id = sqlc.arg(id);

-- Accounts whose balance funds the goals.
-- name: ListSavingsAccounts :many
SELECT id, name, current_balance_cents, balance_updated_at
FROM accounts
WHERE type = 'savings' AND archived_at IS NULL
ORDER BY id;
