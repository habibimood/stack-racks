-- +goose Up
-- Groceries is its own built-in category (owner decision, 2026-11-20), split
-- out of Food & Drink so groceries (a need) and dining (a want) can be budgeted
-- separately. Like Credit Card Payment, it maps from a Plaid detailed category.
INSERT INTO categories (name, plaid_primary, plaid_detailed, kind, custom, color, created_at) VALUES
    ('Groceries', NULL, 'FOOD_AND_DRINK_GROCERIES', 'expense', 0, '#059669', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

UPDATE transactions
SET bank_category_id = (SELECT id FROM categories WHERE plaid_detailed = 'FOOD_AND_DRINK_GROCERIES'),
    updated_at       = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE plaid_category_detailed = 'FOOD_AND_DRINK_GROCERIES';

-- The owner's grocery stores. Plaid files Walmart and Target under
-- superstores, so they need rules; the others are rules too so they stay
-- groceries whatever Plaid says. Keys are package rules' MatchKey of the
-- merchant names Plaid sends ("H-E-B" -> "m:h e b"); "d:target" is a Target
-- purchase that came without a merchant name. A rule is only added where such
-- transactions exist (so empty databases get no rules). These are ordinary
-- rules the owner can re-point or delete; a category picked by hand still wins.
WITH k (match_key, label) AS (VALUES
    ('m:h e b',   'H-E-B'),
    ('m:kroger',  'Kroger'),
    ('m:walmart', 'Walmart'),
    ('m:aldi',    'Aldi'),
    ('m:target',  'Target'),
    ('d:target',  'Target (bank description)')
)
INSERT INTO category_rules (match_key, label, category_id, created_at, updated_at)
SELECT k.match_key, k.label, c.id, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM k CROSS JOIN categories c
WHERE c.plaid_detailed = 'FOOD_AND_DRINK_GROCERIES'
  AND EXISTS (SELECT 1 FROM transactions t WHERE t.match_key = k.match_key)
ON CONFLICT (match_key) DO UPDATE
SET category_id = excluded.category_id,
    updated_at  = excluded.updated_at;

-- Same as the ApplyRules query: bring rule categories up to date.
UPDATE transactions
SET rule_category_id = (SELECT r.category_id FROM category_rules r WHERE r.match_key = transactions.match_key),
    updated_at       = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE rule_category_id IS NOT (SELECT r.category_id FROM category_rules r WHERE r.match_key = transactions.match_key);

-- +goose Down
-- Intentionally not provided: forward-only.
