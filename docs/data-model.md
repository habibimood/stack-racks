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
| `transactions_cursor` | TEXT | `/transactions/sync` cursor (step 3b) |
| `status` | TEXT | `ok`, `login_required`, `error` |
| `last_error_code` | TEXT | Plaid error code from the last failure |
| `last_synced_at`, `created_at`, `updated_at` | TEXT | Timestamps |

Unlinking an institution calls Plaid `/item/remove` (stops billing), then archives its accounts
and clears their `plaid_item_id`. Account rows and history are kept.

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
