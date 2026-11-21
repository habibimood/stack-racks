-- +goose Up
-- Every category has a display color (lowercase #rrggbb) used by charts in the
-- web and Android apps. The owner can change it, built-in categories included.
ALTER TABLE categories ADD COLUMN color TEXT NOT NULL DEFAULT '#71717a'
    CHECK (length(color) = 7 AND color GLOB '#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]');

UPDATE categories SET color = CASE plaid_primary
    WHEN 'INCOME'                    THEN '#22c55e'
    WHEN 'LOAN_DISBURSEMENTS'        THEN '#10b981'
    WHEN 'LOAN_PAYMENTS'             THEN '#f97316'
    WHEN 'TRANSFER_IN'               THEN '#0ea5e9'
    WHEN 'TRANSFER_OUT'              THEN '#64748b'
    WHEN 'BANK_FEES'                 THEN '#ef4444'
    WHEN 'ENTERTAINMENT'             THEN '#a855f7'
    WHEN 'FOOD_AND_DRINK'            THEN '#f59e0b'
    WHEN 'GENERAL_MERCHANDISE'       THEN '#3b82f6'
    WHEN 'HOME_IMPROVEMENT'          THEN '#84cc16'
    WHEN 'MEDICAL'                   THEN '#ec4899'
    WHEN 'PERSONAL_CARE'             THEN '#d946ef'
    WHEN 'GENERAL_SERVICES'          THEN '#06b6d4'
    WHEN 'GOVERNMENT_AND_NON_PROFIT' THEN '#6366f1'
    WHEN 'TRANSPORTATION'            THEN '#eab308'
    WHEN 'TRAVEL'                    THEN '#14b8a6'
    WHEN 'RENT_AND_UTILITIES'        THEN '#8b5cf6'
    WHEN 'OTHER'                     THEN '#78716c'
    ELSE color
END
WHERE custom = 0;

-- Existing custom categories take the custom palette in creation order (the
-- same palette package transactions uses for new ones).
WITH palette (n, color) AS (VALUES
    (0, '#f43f5e'), (1, '#0369a1'), (2, '#15803d'), (3, '#b45309'), (4, '#7e22ce'),
    (5, '#0f766e'), (6, '#c2410c'), (7, '#4338ca'), (8, '#a16207'), (9, '#be185d')
),
ranked (id, n) AS (
    SELECT id, (row_number() OVER (ORDER BY id) - 1) % 10 FROM categories WHERE custom = 1
)
UPDATE categories
SET color = (SELECT p.color FROM ranked r JOIN palette p ON p.n = r.n WHERE r.id = categories.id)
WHERE custom = 1;

-- App-wide settings shared by the web and Android apps: exactly one row.
-- report_view: the monthly report's default chart (pie or treemap).
CREATE TABLE settings (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    report_view TEXT    NOT NULL DEFAULT 'pie' CHECK (report_view IN ('pie', 'treemap')),
    updated_at  TEXT    NOT NULL
) STRICT;

INSERT INTO settings (id, updated_at) VALUES (1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- +goose Down
-- Intentionally not provided: forward-only.
