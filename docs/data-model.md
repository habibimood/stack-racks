# Data model

Conventions that apply to every table. Decide once, apply everywhere.

## Conventions

| Concern | Rule |
| --- | --- |
| Database | SQLite via `modernc.org/sqlite` (confirmed). Foreign keys on, WAL journal mode. |
| Money | `INTEGER` cents (`int64` in Go). Never floats, in any layer. Convert only for display. |
| Currency | USD only. No currency column. Multi-currency is out of scope. |
| Calendar dates | `TEXT`, `YYYY-MM-DD` (e.g. transaction date, opening balance date). |
| Timestamps | `TEXT`, RFC 3339 in UTC with `Z` suffix (e.g. `2026-11-16T14:03:00Z`). |
| IDs | `INTEGER PRIMARY KEY` (autoincrement rowid), exposed as `int64`. |
| Deletion | Accounts are archived (`archived_at`), never hard-deleted, so history survives. |
| Migrations | `goose`, forward-only, embedded in the server binary and applied at startup. |

## Sign conventions

- **Transaction amounts:** negative = money out of the account, positive = money in.
- **Balances:** asset accounts (checking, savings, cash, investment) are normally positive.
  Liability accounts (`credit_card`, `loan`) are normally **negative**: a card with $500 owed
  has a balance of `-50000`. The API rejects a positive *opening* balance on a liability account,
  because that is almost always a sign mistake. A derived balance can still go briefly positive
  after an overpayment; that is allowed.
- With these signs, net worth is a plain sum of balances and a card purchase (negative amount)
  makes the balance more negative, matching the transaction sign convention.

## Tables (step 1)

### `user_credentials`

Single row (enforced with `CHECK (id = 1)`). There is no users table: this is a single-user app.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | Always 1 |
| `password_hash` | TEXT | argon2id, PHC string format (`$argon2id$v=19$m=...,t=...,p=...$salt$hash`) |
| `updated_at` | TEXT | Timestamp |

### `sessions`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | |
| `token_hash` | BLOB | SHA-256 of the bearer token. The raw token is never stored. Unique. |
| `created_at` | TEXT | Timestamp |
| `expires_at` | TEXT | Timestamp |
| `last_used_at` | TEXT | Timestamp |

### `accounts`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | |
| `name` | TEXT | Required, non-empty |
| `type` | TEXT | `checking`, `savings`, `credit_card`, `cash`, `investment`, `loan`, `other` (CHECK constraint) |
| `institution` | TEXT | Nullable, free text (e.g. bank name) |
| `opening_balance_cents` | INTEGER | Default 0. Signed per the conventions above |
| `opening_balance_date` | TEXT | Nullable date. Required when `opening_balance_cents` is non-zero |
| `archived_at` | TEXT | Nullable timestamp. Non-null = archived |
| `created_at` | TEXT | Timestamp |
| `updated_at` | TEXT | Timestamp |

Columns added for Plaid-linked accounts (migration 3):

| Column | Type | Notes |
| --- | --- | --- |
| `plaid_item_id` | INTEGER | FK to `plaid_items.id`. Null for manual accounts and after unlinking |
| `plaid_account_id` | TEXT | Plaid's `account_id`. Unique when set |
| `mask` | TEXT | Last 2-4 characters of the account number, from the bank |
| `current_balance_cents` | INTEGER | Bank-reported balance. **Negated for credit and loan accounts** (Plaid reports owed as positive) |
| `available_balance_cents` | INTEGER | As reported. For credit cards this is remaining credit (positive) |
| `credit_limit_cents` | INTEGER | As reported |
| `balance_updated_at` | TEXT | Timestamp of the last fetch from Plaid |

For linked accounts the bank balance is the source of truth; the opening balance is unused, and
`type` and opening balance cannot be edited. Users can still rename and archive. Names come from
Plaid only when the account is first created, so renames survive later syncs.

### `plaid_items`

One row per linked institution (a Plaid Item). Plaid bills Transactions per Item, so the
database allows at most one Item per institution.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | |
| `plaid_item_id` | TEXT | Plaid's `item_id`. Unique |
| `access_token_enc` | BLOB | AES-256-GCM ciphertext (`version | nonce | ciphertext`), bound to `plaid_item_id` as associated data. Key: `PF_TOKEN_ENCRYPTION_KEY` |
| `institution_id`, `institution_name` | TEXT | From Plaid |
| `transactions_cursor` | TEXT | `/transactions/sync` cursor; advances only after a sync is fully stored |
| `status` | TEXT | `ok`, `login_required`, `error` |
| `last_error_code` | TEXT | Plaid error code from the last failure |
| `last_synced_at`, `created_at`, `updated_at` | TEXT | Timestamps |

Unlinking an institution calls Plaid `/item/remove` (stops billing), then archives its accounts
and clears their `plaid_item_id`. Account rows and history are kept.

Migration 6 adds `plaid_env` (`sandbox` or `production`; existing rows are `sandbox`). The server
refuses to start when the database holds Items from a different environment than `PF_PLAID_ENV`:
use one database file per environment.

### `plaid_link_sessions` (migration 6)

Plaid **Hosted Link** sessions. Plaid hosts the whole bank login, including OAuth redirects, so
the server needs no public URL and no webhooks. The user opens `hosted_link_url`; the server then
calls `/link/token/get` when asked to complete the session.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | |
| `link_token` | TEXT | Plaid link token. Unique. Never returned by the API or logged |
| `hosted_link_url` | TEXT | Page the user opens (valid 30 minutes) |
| `mode` | TEXT | `add` (new institution) or `update` (re-login to an existing Item) |
| `plaid_item_id` | INTEGER | FK to `plaid_items.id` (`ON DELETE SET NULL`). Target for update; result for add |
| `status` | TEXT | `pending`, `completed`, `failed`, `expired` |
| `error_code` | TEXT | Plaid error code, `USER_EXITED`, `ALREADY_LINKED`, ... |
| `expires_at`, `created_at`, `updated_at` | TEXT | Timestamps |

- **Add:** on success the public token is exchanged once (completions are serialized and final
  states are never re-processed), the Item and accounts are stored, and a first sync runs. A
  duplicate institution is removed at Plaid so it is not billed.
- **Update:** Plaid documents no server-side success signal, so a finished session is confirmed
  with `/accounts/get` (free) before the Item's status returns to `ok`.
- **Expired:** never opened before `expires_at`, or no result six hours after that (Plaid keeps
  session results for six hours).

### `categories` (migration 4)

Seeded with the 18 Plaid personal finance category (PFC v2) **primaries** (e.g. `FOOD_AND_DRINK`
→ "Food & Drink"). Plaid's detailed categories are not selectable; they are stored on each
transaction for information and for transfer detection (2c). The owner can add **custom
categories** (migration 7).

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | |
| `name` | TEXT | Unique display name |
| `plaid_primary` | TEXT | Unique PFC v2 primary, or null for future custom categories |
| `created_at` | TEXT | Timestamp |

### `transactions` (migration 4)

One table for every source. All writes go through `internal/ingest` (one pipeline).

| Column | Type | Notes |
| --- | --- | --- |
| `id` | INTEGER | |
| `account_id` | INTEGER | FK to `accounts.id` |
| `source` | TEXT | `plaid` or `csv` |
| `external_id` | TEXT | Plaid `transaction_id` (or a CSV-derived id). **Unique with `source`**: duplicate detection |
| `date` | TEXT | Posted date (transaction date while pending) |
| `authorized_date` | TEXT | Nullable |
| `amount_cents` | INTEGER | Signed: negative = money out. Plaid amounts are negated on ingest |
| `description` | TEXT | Bank's original description |
| `merchant_name`, `merchant_logo_url` | TEXT | From Plaid, nullable |
| `pending` | INTEGER | 0/1 |
| `pending_external_id` | TEXT | For a posted transaction: the pending one it replaces |
| `plaid_category_primary`, `plaid_category_detailed` | TEXT | Raw PFC v2 values |
| `bank_category_id` | INTEGER | Category mapped from the primary (unknown primaries → Other) |
| `category_id` | INTEGER | **User edit.** Overrides `bank_category_id`; null = use the bank's |
| `display_name` | TEXT | **User edit.** Shown instead of merchant/description |
| `notes` | TEXT | **User edit** |
| `hidden` | INTEGER | **User edit.** 0/1; hidden from lists and reports |
| `removed_at` | TEXT | Set when the bank withdraws the transaction |
| `created_at`, `updated_at` | TEXT | Timestamps |

Rules:

- **Read-only from the bank.** Only the user-edit columns can be changed through the API, and
  bank re-syncs never overwrite them. No split transactions, except paybacks (migration 21).
- **Effective category** = `category_id` (manual) if set, else `rule_category_id` (merchant
  rule, migration 7), else `bank_category_id`.
- **Pending → posted.** When a posted transaction arrives with `pending_external_id`, it inherits
  the pending transaction's user edits.
- **Removed transactions are kept**, flagged with `removed_at`, and excluded from lists and
  reports by default. They are never deleted.
- **Refunds** are positive amounts in a spending category. They offset spending in reports
  (a $100 purchase and its $100 refund net to $0). They are not hidden.

### Transfers (migration 5)

Columns added:

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `categories` | `kind` | TEXT | `expense`, `income`, `transfer` (CHECK). Default `expense` |
| `categories` | `plaid_detailed` | TEXT | Plaid detailed category mapped to this category, overriding the primary. Unique when set |
| `transactions` | `transfer_match_id` | INTEGER | FK to the other side of an internal transfer. Set on both rows by the server |

Category kinds: Income → `income`; Transfer In, Transfer Out, Loan Disbursements, and the added
**Credit Card Payment** category (Plaid detailed `LOAN_PAYMENTS_CREDIT_CARD_PAYMENT`) → `transfer`;
everything else, **including Loan Payments** (car, mortgage, student loan), → `expense`.
**Groceries** (migration 10, Plaid detailed `FOOD_AND_DRINK_GROCERIES`) is a built-in `expense`
category split out of Food & Drink; migration 10 also added merchant rules for the owner's grocery
stores (H-E-B, Kroger, Walmart, Aldi, Target) where they had transactions.

**Matching** (`internal/transfers`, run by the ingestion pipeline after every batch and after a
category edit): an outflow and an inflow pair when they are posted, not removed, in different
accounts, exactly opposite amounts, and dated at most 5 days apart, and both have a `transfer`
category, or one side is a Loan Payment and the inflow lands on a loan or credit-card account.
Oldest outflow first, closest date, lowest id. Pairs that stop qualifying (recategorized, removed,
amount or date changed) are unpaired on the next run. The user's override is the category: moving
a side to a non-transfer category unpairs it.

**Flow** (how each transaction counts in reports, exposed as `flow` in the API):

| Flow | When |
| --- | --- |
| `excluded` | Hidden or removed |
| `spending` | Expense category (refunds offset). Also the paying side of a paired loan payment, and an unpaired transfer *out* of an asset account (card payment to an unlinked card, Zelle sent, transfer to another bank) |
| `income` | Income category on an asset account |
| `transfer_internal` | Both sides of a paired transfer or card payment; the loan-account side of a loan payment; an unpaired transfer on a card or loan account; an unpaired Credit Card Payment coming *in* to an asset account; income or a credit landing on a liability account |
| `transfer_external` | Unpaired transfer *into* an asset account, e.g. Zelle received from a person. Not income, but counted in net cash flow |
| `payback` | A `transfer_external` marked as a payback that applies (see Paybacks). Only what doesn't fit counts as received from people |

Credit-card spending is counted at purchase time, by category. A card payment paired with its
linked card is never spending (it would count the same dollars twice). While the card is not
linked its purchases are invisible, so the payment counts as spending instead (owner decision,
2026-11-20); linking the card pairs the payment and it stops counting. Flows are computed when
transactions are read, so this switch needs no data migration.

### Custom categories and merchant rules (migration 7)

Columns and table added:

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `categories` | `custom` | INTEGER | 0/1. Owner-created. Built-in categories (`custom = 0`) cannot be renamed or deleted |
| `transactions` | `match_key` | TEXT | Merchant key for rules, computed by `internal/rules`. `''` = nothing to match on; NULL = not yet computed (backfilled on the next rules run) |
| `transactions` | `rule_category_id` | INTEGER | Category from the matching rule. Maintained by the server, never edited directly |

`category_rules`: `id`, `match_key` (unique), `label` (merchant as shown to the owner),
`category_id`, `created_at`, `updated_at`.

**Custom categories** have a name (unique ignoring case, at most 50 characters) and a kind
(`expense` by default). They can be renamed or change kind (transfer pairs are re-checked). A
custom category can be deleted only when no visible transaction has it as a manual category and
no rule points at it; the API says which ("Category has 3 transactions. Re-categorize them before
deleting it."). Transactions the bank removed don't block deletion; their manual category is
cleared.

**Merchant rules** ("transactions from this merchant go in this category"):

- Created from a transaction: `PATCH /transactions/{id}` with `category_id` and `create_rule: true`.
  Creating a rule for a merchant that already has one re-points it. The transaction itself then
  follows the rule (its manual category is cleared).
- **Match key:** the bank's merchant name, lowercased with punctuation normalized (`m:starbucks`).
  Without a merchant, the bank description with labelled reference values (`ID:…`, `CONF# …`) and
  every word containing a digit removed (`d:zelle payment to jane roe conf`). Bank of America
  checking transactions mostly use the description; card purchases usually have a merchant.
- Rules apply to **past and future** transactions: after every ingestion batch and every rule
  change, `rule_category_id` is recomputed for all transactions, then transfer pairs are re-checked
  (a rule can move a transaction into or out of a transfer category).
- **A manual category always wins** over a rule. Deleting a rule returns its transactions to the
  bank's category.
- Matching is exact on the key. No "contains" rules, amount or account conditions.

## Reports (step 4)

Computed on the server (`internal/reports`) from each transaction's flow; nothing is stored.

- **Month** = the month of the transaction's `date` (posted date, or transaction date while
  pending). **Pending transactions count.**
- **Report amounts are positive cents** ("spent `123456`" = $1,234.56 out). Transactions keep
  their stored sign (negative = money out).
- **Spending** = `spending` flow, net of refunds. A category can be negative in a month whose
  refunds exceed its purchases. **Income** = `income` flow. **Received from people** =
  `transfer_external` (always money in; money sent to people is spending, so
  `sent_to_people_cents` is always 0), plus the part of a `payback` that doesn't fit.
  `transfer_internal` and `excluded` count nowhere.
- Everything is added up with each transaction's **counted amount** (`counted_cents`): the amount,
  less what was paid back on a purchase, or less what went to a payback (see Paybacks).
- **Net savings** = income − spending. **Net cash flow** = net savings + received from people.
- Breakdowns: spending and income by category, spending and income by account (card purchases
  count on the card), top 10 merchants (grouped by the rules' merchant key, net spending, only
  positive), and a trend of the last N months (default 6, max 24). Optional account filter.
- Known gap: a pending transfer between own accounts can't be paired until it posts (pairing uses
  posted transactions only), so it shows as sent to / received from people for a day or two.
  It never counts as spending.

## Budgets (migrations 8 and 11)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `budget_default_history` | `category_id`, `from_month` | INTEGER, TEXT | Primary key. FK to `categories.id`, `ON DELETE CASCADE`. `from_month` is `YYYY-MM`; `0000-01` = since the beginning |
| | `amount_cents` | INTEGER | ≥ 0, or NULL = recurring budget removed from that month on |
| | `updated_at` | TEXT | Timestamp |
| `budget_overrides` | `category_id`, `month` | INTEGER, TEXT | Primary key. `month` is `YYYY-MM`. FK cascades like above |
| | `amount_cents` | INTEGER | ≥ 0. Replaces the default for that month |
| | `updated_at` | TEXT | Timestamp |

- A month's budget for a category = its override, else the recurring budget in effect that month
  (the history row with the latest `from_month` ≤ the month), else none. **No rollover.**
- Recurring budgets take effect from a month (migration 11 replaced `budget_defaults`), so past
  months keep the budget they had. A change applies from the current month (server's local date);
  a category's first recurring budget applies since the beginning; `applies_from: all_months`
  rewrites every month. Removing one ends it from the current month.
- **Expense categories only** (built-in or custom). Budgets on a category whose kind later changes
  away from `expense` are kept but ignored. `0` is a valid budget. Maximum $10,000,000.
- Budgets are deleted with their (custom) category; they don't block deleting it.
- `GET /budgets?month=` returns every expense category with default, override, effective budget,
  spent, and remaining (negative when over), plus totals including spending outside budgeted
  categories. Spending is computed exactly as in the monthly report. It also returns the month's
  period (past/current/future, days elapsed), each category's alert (`near` at the `budget_alert_percent` setting,
  default 80%, `reached` at 100%; the setting is echoed as `alert_percent`) and projected month-end spending (straight-line pace, current month only), and the top 3
  over-budget categories. `GET /budgets/history` returns budget vs. actual totals per month.

## Category colors and settings (migration 9)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `categories` | `color` | TEXT | Lowercase `#rrggbb` chart color. Editable for every category, built-in included |
| `settings` | `id` | INTEGER | Always 1: exactly one row |
| | `report_view` | TEXT | `pie` or `treemap`: the monthly report's default chart, shared by web and Android |
| | `updated_at` | TEXT | Timestamp |

- Built-in categories get fixed distinct colors in the migration. New custom categories take the
  first unused color of a 10-color custom palette (cycling once all are used); custom categories
  that existed before migration 9 took the palette in creation order.
- `GET /settings` and `PATCH /settings` read and change the settings row.

## Account colors and budget alert percent (migration 12)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `accounts` | `color` | TEXT NULL | Lowercase `#rrggbb` chart color chosen by the owner. NULL = not chosen: the API returns a color from a fixed 8-color palette (blues, purples, neutrals; no red or green) picked by account id |
| `settings` | `budget_alert_percent` | INTEGER | 1-99, default 80. A budgeted category is `near` once spending reaches this percent of its budget; one setting for every category |

- `PATCH /accounts/{id}` takes `color`, bank-linked accounts included. Monthly report accounts
  carry their color (the spend-by-account chart).

## Budget builder (migration 13)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `categories` | `budget_group` | TEXT | `needs`, `wants` (default) or `savings`. Movable for every category, built-in included. The migration puts Rent & Utilities, Loan Payments, Medical, Transportation, Bank Fees, Government & Non-Profit, General Services, Groceries and the custom "Car Payments" in needs |
| `settings` | `planned_income_cents` | INTEGER NULL | ≥ 0. The monthly income chosen in the builder; NULL = never chosen |
| | `budget_template` | TEXT NULL | `50_30_20`, `70_20_10` or `zero_based`; NULL = none |

- Templates split income Needs/Wants/Savings: 50/30/20 and 70/20/10. A group's target is split
  across its categories in proportion to their 6-month average spending, in whole dollars
  (largest remainder). Categories with no history get no suggestion. Zero-based suggests each
  category's 6-month average rounded up to a dollar (else its current budget); none suggests
  the current budget.
- Averages use the last 3 and 6 full months, but only months the data covers (from the first
  transaction's month), so a short history isn't diluted by empty months.
- Recurring deposits (`internal/recurring`, shared with the later recurring-payments feature):
  income grouped by merchant, same-day deposits combined, at least 3 occurrences, cadence from
  the median gap (weekly 5–9 days, biweekly 12–17, monthly 26–35; at least half the gaps in
  range), still active if the last one is within 1.5 gaps + 7 days. Monthly = typical × per
  year / 12.
- `GET /budgets/builder?template=&income_cents=` returns income options (planned, last month,
  3/6-month averages, recurring), group targets, and every expense category with its current
  budget, history, and suggestion. Income defaults to the planned income, else recurring, else
  the 3-month average.
- `PUT /budgets/builder` saves in one transaction: each listed category's recurring budget
  (`amount_cents` null clears it) from this month or `all_months`, drops that category's
  override for the current month, and stores the planned income and template. Saving more than
  the income is allowed; the response's `left_cents` is then negative.

## Savings goals (migration 14)

`savings_goals`: `name`, `target_cents` (1 to $10M), optional `target_month` (YYYY-MM), `priority` (lower fills first among open goals), `completed_at` (NULL while open).

- **Progress is never entered by hand.** The balance of the linked savings accounts (`accounts.type = 'savings'`, not archived, Plaid `current_balance_cents`) is split over the goals in order: completed goals first (oldest completion first; their money stays set aside), then open goals by priority. Each takes up to its target from what is left.
- **Completion:** `GET /goals` completes (archives) any open goal the balance now covers. A completed goal never reopens and can't be changed; deleting it frees its money for the others. If the balance later drops below a completed goal, its `remaining_cents` shows the shortfall.
- **Contributions** (by month, 12 months): money into the savings accounts minus money out. Interest (Plaid detailed `INCOME_INTEREST*`) raises the balance but is not a contribution. Removed transactions don't count; hidden ones do (the money still moved). `withdrawals_cents > 0` this month is flagged by the clients; a withdrawal lowers progress from the lowest-priority goal up.
- **Monthly need** (open goals with a target month): (target - saved at the start of this month) / months left including this one, rounded up to the cent; a past-due goal needs it all now. The start-of-month balance is the balance minus this month's contributions and interest, so the need holds still while the month's deposits arrive.
- **Pace:** average contribution over the 3 full months before this one. Open goals are projected in priority order (each waits for the ones ahead); `on_track` = projected month <= target month. With no positive average there is no projection and a dated goal is off track.

## Recurring payments (migration 15)

Bills and subscriptions are **detected, not stored** (`internal/recurring`, `internal/bills`), so they follow every sync. The only table is `recurring_dismissals` (`merchant_key`, `name`, `dismissed_at`): merchants the owner marked "not a bill". They stay hidden until restored.

- **Detection:** spending only (flow `spending`, money out; internal transfers and savings moves never count). Payments are grouped by merchant key (the merchant, else the cleaned bank description) over the full bank history (25 months), with same-day payments combined. A series' cadence is the band its median gap falls in, and at least half the gaps must fall there too: weekly 5–9 days, biweekly 12–17, monthly 26–35, quarterly 80–100, twice a year 170–195, yearly 350–380. It needs 3 payments, or 2 for yearly. A series that has missed 1.5 intervals plus a week has stopped and drops out.
- **Amounts:** `typical_cents` is the median payment. `varies` means a payment was more than 10% off it. `monthly_cents` = typical × payments a year / 12, rounded to the cent. `yearly_cents` = typical × payments a year.
- **Calendar** (`GET /recurring?month=`, this month to 12 months ahead): a month's actual payments are `paid`. Expected dates step from the last payment (monthly-based cadences keep its day of month, clamped to shorter months). An expected date is `due` if it is today or later, else `late`. `due_cents` is due + late, at the typical amount. Paychecks (recurring deposits, detected as for the budget builder) are on the calendar too, as `kind: paycheck` entries with the same statuses. They are for viewing only and count in no total.
- **Ids:** a bill's id is the first 16 hex characters of the SHA-256 of its merchant key, so the key itself never leaves the server.
- Recurring deposits (paychecks) for the budget builder use the same detection with the weekly-to-monthly cadences only, over income.

## Insights (no tables)

`GET /insights?month=` (`internal/insights`) is computed from the report and budget logic, so its numbers match those pages. This month or earlier; defaults to this month.

- **Top categories:** the 5 categories with the most net spending (uncategorized included, net-negative ones left out), each against the previous month. For the current month both sides cover days 1 to today (`through_day`, capped at the previous month's length), so a partial month isn't compared with a full one. `change_percent` is rounded and null when last month had no positive spending (new).
- **Overspending:** budgeted expense categories over budget (spent > budget, by the budget in effect that month, overrides included) **3 or more full months in a row**, ending at `streak_through`: the month itself, or the month before while it's still running. A month at or under budget, or without a budget, ends the streak. Streaks are followed back up to 24 months. Sorted by streak length, then total over.
- **Savings:** saved = income - spending (as in reports: internal transfers don't count, money from people isn't income). `rate_bp` = saved / income in basis points, rounded half away from zero, null without income. Given for the month (so far), a 12-month trend, year to date (January through the month, summed before dividing), and all time (everything up to the month's end; `since` = first income or spending).

## Display name (migration 16)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `settings` | `display_name` | TEXT | At most 40 characters, default `''`. The owner's name for the dashboard greeting; empty = not set. Trimmed on save; set on the Profile page |

## Category icons (migration 17)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `categories` | `icon` | TEXT | A Google Material Symbols name (1-50 of `a-z`, `0-9`, `_`), default `category`. Editable for every category, built-in included |

- The migration gives every built-in a default (Food & Drink `restaurant`, Groceries
  `shopping_cart`, Rent & Utilities `home`, Travel `flight`, Credit Card Payment `credit_card`, ...).
- The server checks only the name's shape. The web app self-hosts a subset of the Material
  Symbols Rounded font with the icons its picker offers, and shows `category` for any name it
  doesn't have. Android has Material Symbols natively.

## Renaming built-in categories (migration 19)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `categories` | `default_name` | TEXT NULL | A built-in category's original name; NULL for custom categories |

- Built-in categories can be renamed like custom ones (unique names, ignoring case). They still
  can't be deleted or change kind. Sending `default_name` as the name resets a rename.
- Bank transactions map to built-ins by `plaid_primary` / `plaid_detailed`, so a rename never
  changes where they land.

## Tags and cash entries (migration 18)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `tags` | `id` | INTEGER | Primary key |
| | `name` | TEXT | 1-50 characters, spaces collapsed; unique ignoring case |
| `transactions` | `tag_id` | INTEGER NULL | User-editable, like `category_id`. At most one tag per transaction |
| `cash_entries` | `id` | INTEGER | Primary key |
| | `tag_id` | INTEGER | The tag it belongs to; deleted with the tag |
| | `date` | TEXT | YYYY-MM-DD |
| | `amount_cents` | INTEGER | The amount spent, always positive |
| | `description` | TEXT | 1-100 characters |
| | `notes` | TEXT NULL | |

- A tag is created by name when the owner tags a transaction with a name no tag has, or
  directly (`POST /tags`). Renaming keeps its transactions; deleting untags them and deletes
  its cash entries.
- A posted transaction inherits the tag of the pending one it replaces, like other edits.
  Bank re-syncs never change `tag_id`.
- **A tag's cash entries live only in its report.** Budgets, monthly reports, insights, recurring
  and the dashboard never count them, so cash can't be counted twice. Cash entries on a
  withdrawal (cash lines, migration 22) are different: see Cash lines. They are fully
  editable and deletable.
- **Tag report** (`GET /reports/tags/{id}`): all dates; the tag's transactions in the chosen
  accounts (hidden and removed left out). Spending counts like the monthly report (only
  `flow = spending`, refunds subtract); income and internal transfers are listed but not counted.
  Spending is split by each transaction's effective category (null = uncategorized), largest
  first, with each category's count of spending transactions. Cash is added to the total when
  included; clients draw it as its own "Cash" slice next to the categories.
- **Bulk edit** (`POST /transactions/bulk`): one category, tag, or hidden change for up to 500
  transactions, all or nothing. It never creates merchant rules.

## Cash lines (migration 22)

Cash spent from a withdrawal, entered by hand (owner decisions, 2026-12-30, issue #62).
Migration 22 rebuilds `cash_entries` (SQLite can't drop `NOT NULL`) and keeps every entry as a
tag entry.

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `cash_entries` | `tag_id` | INTEGER NULL | Now optional: set on a tag's entry |
| | `withdrawal_id` | INTEGER NULL | The withdrawal a cash line belongs to. Exactly one of `tag_id` and `withdrawal_id` is set |
| | `category_id` | INTEGER NULL | An expense category. Required on a cash line, optional on a tag's entry (shown only; it still counts in the Cash slice) |

- **Which withdrawals** (`cash_withdrawal` in the API): money out of a checking or savings account
  that counts as spending (flow `spending`, so not a paired transfer) and is a cash withdrawal by
  the bank (Plaid detailed `TRANSFER_OUT_WITHDRAWAL`) or in a Transfer Out category.
- **How they count:** each line counts as spending in its category **in the withdrawal's month**
  (the line's own date is for display), and the withdrawal counts only what its lines leave
  (`counted_cents`; `cash_lines_cents` is what the lines account for). The month's total is
  unchanged. Monthly report category lists show a withdrawal once more per line, with `cash_line`
  set.
- **Limits:** lines can't add up to more than the withdrawal less what purchase paybacks cover
  (checked on create and when an amount grows). If the bank later lowers the withdrawal, lines
  fill it oldest first (date, then id) and the rest doesn't count (`applied_cents`).
- **Tags:** a line has no tag of its own; it follows the withdrawal's tag, so in a tag report the
  withdrawal's dollars appear once, split over the lines' categories. A tag payback is split over
  the same categories.
- **Nothing about the result is stored** (`internal/transactions/cash.go`): lines on a withdrawal
  that is hidden, removed or no longer counts as spending stop counting and are kept. A posted
  transaction takes over the pending one's lines. A category used by a cash entry can't be
  deleted.

## Paybacks (migration 21)

Money received from a person (flow `transfer_external`, e.g. a Zelle) can be marked as paying
back a purchase or a tag (owner decisions, 2026-12-30, issue #62).

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `transactions` | `payback_for_id` | INTEGER NULL | **User edit.** The purchase this money pays back |
| | `payback_tag` | INTEGER | **User edit.** 0/1; this money pays back its own tag. Never set together with `payback_for_id` |

- **For a purchase** (`payback_for_id`): the target must count as spending (money out). The
  payback lowers the purchase's spending **in the purchase's own month and category**, so a
  month already reviewed can change when the money arrives. Several paybacks can go to one
  purchase; they fill it oldest first (by date, then id). Whatever doesn't fit stays received
  money (`counted_cents` on the payback).
- **For its tag** (`payback_tag`): an explicit choice; tagging money alone changes nothing. The
  payback lowers the tag's net spending (all accounts, all dates, after purchase paybacks),
  split over the tag's categories with positive spending in proportion to each, **in the
  payback's own month**. Shares are rounded down and the leftover cents go to the largest
  remainders. It can't take the tag below zero; several tag paybacks fill it oldest first and
  the rest stays received money. Removing the tag ends a tag payback. Monthly report category
  lists show a tag payback once under each category it lowers, with that share as
  `counted_cents`. Tag paybacks follow the money's account in a tag report's account filter.
- **Nothing is stored about the result.** How much applies (`applied_cents`, `paid_back_cents`)
  is worked out whenever transactions are read (`internal/transactions/paybacks.go`). A payback
  stops applying, without being unlinked, when its money is hidden, removed or recategorized,
  or when its purchase is hidden, removed or no longer spending.
- **Pending → posted:** a posted transaction inherits `payback_for_id` and `payback_tag` from
  the pending one, and paybacks pointing at a pending purchase move to the posted one.
- Budgets, monthly reports, insights, the budget builder's averages and tag reports use counted
  amounts. Recurring bills and savings goals use the bank amounts.
- `GET /transactions/{id}/payback-targets` lists the purchases a payback can be for: spending
  from a year before the money to 60 days after, newest first, at most 300, with what other
  paybacks leave.

## Plaid sync

- `/transactions/sync` with the cursor stored on `plaid_items`. All pages are fetched first, then
  applied with fresh balances in one database transaction; the cursor only advances on success.
  On `TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION` the read restarts from the saved cursor.
- Runs every `PF_PLAID_SYNC_INTERVAL` (default 24h; checked hourly, and at startup) and on demand
  via `POST /api/v1/plaid/items/{id}/sync`. Items in `login_required` are skipped by the schedule.
- Never calls `/transactions/refresh` (billed separately).

### Sync runs (migration 20)

| Table | Column | Type | Notes |
| --- | --- | --- | --- |
| `sync_runs` | `id` | INTEGER | Primary key; the alert key is `sync_complete:{id}` |
| | `synced_at` | TEXT | RFC 3339 UTC, when the run finished |
| | `manual` | INTEGER | 1 = Sync now, 0 = the schedule |
| | `bank_count` | INTEGER | Banks synced successfully in the run (at least 1) |
| | `posted_count` | INTEGER | Transactions newly posted in the run |

- One row per scheduled run that synced at least one bank (all due banks together) and per
  Sync now. A scheduled check with nothing due, or where every bank failed, records nothing.
  The first sync right after linking (up to two years of history) is not recorded.
- Posted = inserted as posted, or a pending row updated in place to posted. A pending
  transaction counts once, when it posts (Plaid usually adds the posted one under a new id and
  removes the pending one).
- `GET /alerts` reports runs from the last 48 hours as `sync_complete` with `transaction_count`;
  the Android app notifies once per run (issue #45). Only counts are stored.

## Plaid conventions

- Amounts and balances are decoded from Plaid's JSON as exact decimal text and converted with
  `money.ParseCents`; they never pass through a float.
- Plaid transaction amounts are positive for money out. They are negated on ingest to match
  our convention (negative = money out).
- Categories use Plaid's personal finance category taxonomy **v2** (requested explicitly).
- New Items request the maximum 730 days of transaction history (fixed at Item creation).

## Auth

- One password, hashed with argon2id. Set it with `go run ./cmd/server set-password` (reads stdin).
  There is no signup endpoint.
- Login returns an opaque random 32-byte token (base64url). Clients send `Authorization: Bearer <token>`.
- Sessions expire after `PF_SESSION_TTL` (default 30 days). Logout deletes the session row.
- Failed logins are throttled in memory.
