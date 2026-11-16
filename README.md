# Personal Finance Tracker

A private, single-user budgeting and spending tracker inspired by Monarch Money. It pulls transactions from all of my accounts (checking, savings, credit cards) into one place, supports monthly budgets, and produces monthly reports across every account.

Self-hosted on my own hardware and reachable only over Tailscale. Clients: a React web app and a native Android app.

## Status

Early planning and scaffolding. See [Roadmap](#roadmap) for the build order.

## Features (MVP)

- Single-user login with 2FA
- Accounts (checking, savings, credit card) with balances
- Bank sync through Plaid, with CSV import as a fallback
- Unified, searchable transaction list across all accounts
- Categories with rule-based auto-categorization and bulk recategorize
- Transfer and credit-card-payment handling, so spending is never double-counted
- Monthly budgets per category (budgeted vs. actual)
- Monthly reports across all accounts: income, spending, net savings, by category, by account, top merchants, month-over-month trend
- Data export (CSV/JSON)

Out of scope for the MVP: net worth, investments, goals, subscription detection, partner sharing, push notifications, multi-currency.

## Stack

| Layer | Choice |
| --- | --- |
| Backend | Go (`chi`, `sqlc`, `goose`) |
| Database | SQLite via `modernc.org/sqlite` (pure Go) by default; Postgres is the alternative |
| API contract | OpenAPI, with generated TypeScript and Kotlin clients |
| Web | React, Vite, TypeScript, TanStack Query, Recharts |
| Android | Kotlin, Jetpack Compose, Hilt, `BiometricPrompt` |
| Bank sync | Plaid (Trial plan, personal use) |
| Deploy | Docker Compose on personal hardware, behind Tailscale |

## Repository layout

```
personal-finance/
  backend/      Go API server, migrations, SQL queries
  web/          React web app
  android/      Kotlin Android app
  docs/         Design notes, data model, API spec
  CLAUDE.md     Instructions for Claude Code
  SKILLS.md     Development playbook (how I want things built)
```

## Getting started

Setup instructions will be added as each part is scaffolded. Planned prerequisites:

- Go (current stable)
- Node.js (current LTS)
- Docker Desktop
- Android Studio (for the Android app and emulator)
- Tailscale (for private access to the deployed server)

Copy `.env.example` to `.env` and fill in values once it exists. Never commit `.env`.

## Security

- Hosted privately; reachable only over Tailscale
- Passwords hashed with argon2id, TOTP for 2FA
- Plaid access tokens encrypted at rest; keys kept in environment secrets
- Encrypted, tested backups
- Bank login credentials are never stored

## Roadmap

1. Schema, auth, and accounts in Go, with the OpenAPI spec
2. CSV import, transactions, categories, and rules (the shared ingestion pipeline)
3. Plaid sync (Sandbox first, then real accounts)
4. Budgets and monthly report endpoints
5. React web app
6. Kotlin Android app (read-heavy to start)
7. Biometrics, backups, and hardening

## Known risks

- Plaid production OAuth redirects need an HTTPS URL and webhooks need a public endpoint. A Tailscale-only server has neither, so sync will use polling and the OAuth redirect needs a plan (HTTPS hostname or Tailscale Funnel). Verify against Plaid's docs before relying on it.
- Confirm that Transactions is included in Plaid's Trial plan bundle.

## License

Private personal project. No license.
