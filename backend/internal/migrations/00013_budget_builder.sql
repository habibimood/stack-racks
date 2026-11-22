-- +goose Up
-- Budget builder (owner, 2026-11-21): every expense category sits in a budget
-- group (needs, wants, or savings) that the owner can change; templates such
-- as 50/30/20 set a target per group. The group is ignored for income and
-- transfer categories (kept so a custom category can change kind).
ALTER TABLE categories ADD COLUMN budget_group TEXT NOT NULL DEFAULT 'wants'
    CHECK (budget_group IN ('needs', 'wants', 'savings'));

-- Default needs (owner-approved list); everything else starts as a want.
UPDATE categories SET budget_group = 'needs'
WHERE plaid_primary IN ('RENT_AND_UTILITIES', 'LOAN_PAYMENTS', 'MEDICAL', 'TRANSPORTATION',
                        'BANK_FEES', 'GOVERNMENT_AND_NON_PROFIT', 'GENERAL_SERVICES')
   OR plaid_detailed = 'FOOD_AND_DRINK_GROCERIES'
   OR (custom = 1 AND name = 'Car Payments' COLLATE NOCASE);

-- The builder's last choices: the planned monthly income and the template.
-- NULL until the builder is saved; NULL template means none.
ALTER TABLE settings ADD COLUMN planned_income_cents INTEGER
    CHECK (planned_income_cents IS NULL OR planned_income_cents >= 0);
ALTER TABLE settings ADD COLUMN budget_template TEXT
    CHECK (budget_template IS NULL OR budget_template IN ('50_30_20', '70_20_10', 'zero_based'));

-- +goose Down
-- Intentionally not provided: forward-only.
