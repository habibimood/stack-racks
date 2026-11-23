-- +goose Up
-- Every category has an icon: a Google Material Symbols name (lowercase letters,
-- digits, underscores, e.g. "restaurant"). The owner picks it on the Categories
-- page, built-in categories included (owner decision, 2026-11-22). The web app
-- self-hosts the icon font; Android has Material Symbols natively. "category"
-- is the generic default.
ALTER TABLE categories ADD COLUMN icon TEXT NOT NULL DEFAULT 'category'
    CHECK (length(icon) BETWEEN 1 AND 50 AND icon NOT GLOB '*[^a-z0-9_]*');

UPDATE categories SET icon = CASE plaid_primary
    WHEN 'INCOME'                    THEN 'payments'
    WHEN 'LOAN_DISBURSEMENTS'        THEN 'account_balance'
    WHEN 'LOAN_PAYMENTS'             THEN 'request_quote'
    WHEN 'TRANSFER_IN'               THEN 'call_received'
    WHEN 'TRANSFER_OUT'              THEN 'call_made'
    WHEN 'BANK_FEES'                 THEN 'money_off'
    WHEN 'ENTERTAINMENT'             THEN 'movie'
    WHEN 'FOOD_AND_DRINK'            THEN 'restaurant'
    WHEN 'GENERAL_MERCHANDISE'       THEN 'shopping_bag'
    WHEN 'HOME_IMPROVEMENT'          THEN 'home_repair_service'
    WHEN 'MEDICAL'                   THEN 'medical_services'
    WHEN 'PERSONAL_CARE'             THEN 'spa'
    WHEN 'GENERAL_SERVICES'          THEN 'handyman'
    WHEN 'GOVERNMENT_AND_NON_PROFIT' THEN 'volunteer_activism'
    WHEN 'TRANSPORTATION'            THEN 'directions_car'
    WHEN 'TRAVEL'                    THEN 'flight'
    WHEN 'RENT_AND_UTILITIES'        THEN 'home'
    WHEN 'OTHER'                     THEN 'category'
    ELSE icon
END
WHERE custom = 0 AND plaid_primary IS NOT NULL;

UPDATE categories SET icon = 'shopping_cart' WHERE custom = 0 AND plaid_detailed = 'FOOD_AND_DRINK_GROCERIES';
UPDATE categories SET icon = 'credit_card'   WHERE custom = 0 AND plaid_detailed = 'LOAN_PAYMENTS_CREDIT_CARD_PAYMENT';
UPDATE categories SET icon = 'directions_car' WHERE custom = 1 AND name = 'Car Payments' COLLATE NOCASE;

-- +goose Down
-- Intentionally not provided: forward-only.
