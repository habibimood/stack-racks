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

There is no stored current balance. It will be derived from the opening balance plus transactions
(step 2). Balances reported by Plaid (step 3) will be stored separately, not mixed into this.

## Auth

- One password, hashed with argon2id. Set it with `go run ./cmd/server set-password` (reads stdin).
  There is no signup endpoint.
- Login returns an opaque random 32-byte token (base64url). Clients send `Authorization: Bearer <token>`.
- Sessions expire after `PF_SESSION_TTL` (default 30 days). Logout deletes the session row.
- Failed logins are throttled in memory.
