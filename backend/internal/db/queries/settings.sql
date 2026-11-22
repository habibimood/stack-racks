-- name: GetSettings :one
SELECT report_view, budget_alert_percent, display_name, planned_income_cents, budget_template, updated_at FROM settings WHERE id = 1;

-- name: SetReportView :exec
UPDATE settings SET report_view = sqlc.arg(report_view), updated_at = sqlc.arg(now) WHERE id = 1;

-- name: SetBudgetAlertPercent :exec
UPDATE settings SET budget_alert_percent = sqlc.arg(budget_alert_percent), updated_at = sqlc.arg(now) WHERE id = 1;

-- name: SetDisplayName :exec
UPDATE settings SET display_name = sqlc.arg(display_name), updated_at = sqlc.arg(now) WHERE id = 1;

-- name: SetBudgetPlan :exec
UPDATE settings
SET planned_income_cents = sqlc.narg(planned_income_cents),
    budget_template      = sqlc.narg(budget_template),
    updated_at           = sqlc.arg(now)
WHERE id = 1;
