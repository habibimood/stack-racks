# Stack Racks

A private, single-user budgeting and spending tracker inspired by Monarch Money. It pulls transactions from all of my accounts (checking, savings, credit cards) into one place, supports monthly budgets, and produces monthly reports across every account.

Self-hosted on my own hardware and reachable only over Tailscale. Clients: a React web app and a native Android app.

## Status

Backend in progress: auth, accounts, and Plaid sync (including transfer handling and Hosted Link for real institutions) are done, plus custom categories, merchant rules, budgets, and monthly reports. The React web app is in progress: the app shell, login, Accounts, and the monthly Reports page (pie and treemap views) are done. See [Roadmap](#roadmap) for the build order.

## Features (MVP)

- Single-user login (fingerprint sign-in on Android)
- Accounts (checking, savings, credit card) with balances
- Bank sync through Plaid, with CSV import as a fallback
- Unified, searchable transaction list across all accounts
- Custom categories, and merchant rules that categorize past and future transactions
- Transfer and credit-card-payment handling, so spending is never double-counted
- Monthly budgets per category (budgeted vs. actual)
- Monthly reports across all accounts: income, spending, net savings, by category, by account, top merchants, month-over-month trend
- Data export (CSV/JSON)

Out of scope for the MVP: net worth, investments, goals, subscription detection, partner sharing, push notifications from the server (the Android app polls for its own notifications), multi-currency.

## Stack

| Layer | Choice |
| --- | --- |
| Backend | Go (`chi`, `sqlc`, `goose`) |
| Database | SQLite via `modernc.org/sqlite` (pure Go) by default; Postgres is the alternative |
| API contract | OpenAPI, with generated TypeScript and Kotlin clients |
| Web | React, Vite, TypeScript, TanStack Query, React Router, shadcn/ui (Tailwind CSS), Recharts |
| Android | Kotlin, Jetpack Compose, Hilt, `BiometricPrompt` |
| Bank sync | Plaid (pay-as-you-go plan, personal use) via Hosted Link, polled sync; CSV import as fallback |
| Deploy | Docker Compose on personal hardware, Tailscale-only (web and API on one origin, HTTPS via `tailscale serve`) |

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
- Password hashed with argon2id; on Android it can be saved behind a fingerprint (Keystore)
- Plaid access tokens encrypted at rest; keys kept in environment secrets
- Encrypted, tested backups
- Bank login credentials are never stored

## Roadmap

1. ~~Schema, auth, and accounts in Go, with the OpenAPI spec~~ (done)
2. ~~Plaid sync: transactions, categories, transfer handling, Hosted Link for real institutions~~ (done)
3. ~~Custom categories and merchant categorization rules~~ (done; CSV import deferred)
4. ~~Budgets and monthly report endpoints~~ (done)
5. React web app
6. Kotlin Android app (read-heavy to start)
7. Biometrics, backups, and hardening

`CLAUDE.md` holds the detailed status checklist.

## Plaid on a private server

The server is reachable only over Tailscale, so it has no public HTTPS URL for OAuth redirects or webhooks. Linking uses Plaid **Hosted Link** (Plaid hosts the bank login, including OAuth, and the server polls for the result), and transaction sync is polled every 24 hours plus on demand.

## License

Private personal project. No license.
