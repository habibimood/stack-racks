# CLAUDE.md

Instructions for Claude Code. Read this file and `SKILLS.md` at the start of every session.

## Project

A private, single-user personal finance tracker (Monarch-style): accounts, transactions, categories, budgets, and monthly reports across all accounts. Self-hosted on personal hardware behind Tailscale. Clients: React web app and native Kotlin Android app, both talking to one Go API.

Owner works on Windows. Use PowerShell-compatible commands in instructions, keep paths portable, and do not assume a Unix shell.

## Stack

- **Backend:** Go, `chi` router, `sqlc` for SQL, `goose` for migrations
- **Database:** SQLite via `modernc.org/sqlite` (pure Go, no CGO). Postgres (`pgx`) is the alternative; do not switch without asking.
- **API contract:** OpenAPI spec in `docs/openapi.yaml` is the source of truth. Generate the TypeScript client for `web/` and the Kotlin client for `android/` from it.
- **Web:** React, Vite, TypeScript (5.9; `openapi-typescript` does not support 7 yet), TanStack Query, React Router, shadcn/ui on Tailwind CSS, `openapi-fetch`, Recharts. Tests: Vitest + Testing Library. Lint: oxlint
- **Android:** Kotlin, Jetpack Compose, Ktor or Retrofit, Hilt, `BiometricPrompt`, Android Keystore
- **Bank sync:** Plaid (pay-as-you-go plan, personal use) through a minimal hand-written client in `backend/internal/plaid` (no `plaid-go`; amounts are decoded as exact decimals). CSV import is the fallback.
- **Deploy:** Docker Compose (backend and web as containers) on personal hardware, reachable only over Tailscale. nginx in the web container serves the built app and proxies `/api` to the backend (same origin, no CORS); HTTPS via `tailscale serve`. No public hosting (no Vercel/GitHub Pages)

## Repository layout

```
backend/    Go API server, migrations, sqlc queries
web/        React web app
android/    Kotlin Android app
docs/       openapi.yaml, data model, design notes
```

Create directories as they are needed. Do not scaffold parts that are not in the current task.

## Hard rules

1. **Money is `int64` cents.** Never use floats for money, in any language. Convert only at the display edge.
2. **Never commit secrets.** Plaid keys, tokens, passwords, and the database file stay out of git. Use `.env` (gitignored) and keep `.env.example` current.
3. **Never log secrets or financial data.** No tokens, passwords, account numbers, or transaction details in logs or error messages.
4. **Encrypt Plaid access tokens at rest.** Never return them from the API.
5. **Plaid Production approved** by the owner (2026-11-18, step 2d). Keep Sandbox and Production data in separate database files (enforced at startup).
6. **The server owns the logic.** Transfer detection, budget math, and report aggregation live in Go. Clients only render JSON.
7. **Never count the same dollars twice.** A transfer or card payment between two *linked* accounts is not spending (the card purchases are). Money that leaves for an account that is not linked (a card payment to an unlinked card, a Zelle to a person) is spending, so totals match what left the bank (owner decision, 2026-11-20).
8. **One ingestion pipeline.** Plaid sync and CSV import write through the same code path, with duplicate detection.
9. **Migrations are forward-only** and applied with `goose`. Never edit the database by hand and never edit a migration that has already been applied.
10. **Do not hand-edit generated code** (sqlc output, OpenAPI clients). Change the source and regenerate.
11. **Single user.** Do not add multi-user, tenant, or role infrastructure.
12. **No new dependencies without asking.** State what it is, why it is needed, and the alternative.

## Working style

- For anything bigger than a small fix: state a short plan first, wait for a go-ahead, then implement.
- Work in small steps. One task, one commit-sized change.
- Ask when a requirement is ambiguous. Do not guess on money, security, or data-model questions.
- Write tests with the code (see `SKILLS.md`). Run them before saying a task is done.
- Say plainly what was and was not verified. Do not claim something works if it was not run.
- Prefer simple and boring over clever. This is a personal tool; avoid over-engineering.
- Update this file and `docs/` when a decision changes.
- Create a new branch for each feature. Treat `main` as a protected branch
- Commit messages must be prefaced by `feat:`, `fix:`, or `chore:` followed by a short description of the commit
- Branch names must also reflect commit structure: `feat/`, `fix/`, or `chore/` followed by the description of the feature in 3 or less words. 

## Commands

Fill these in as each part is scaffolded.

```
# backend (from backend/)
go test ./...
go vet ./...
sqlc generate                     # after editing internal/db/queries/*.sql or migrations
go run ./cmd/server               # config via PF_* env vars, see .env.example
"<password>" | go run ./cmd/server set-password   # piping avoids echoing it; min 12 chars
# tools: sqlc via `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`; goose runs embedded at startup

# web (from web/)
npm install
npm run dev                       # http://localhost:5173; proxies /api to 127.0.0.1:8080 (PF_API_URL overrides)
npm test
npm run lint
npm run build
npm run generate:api              # after editing docs/openapi.yaml; regenerates src/api/schema.d.ts
npx shadcn@latest add <component> # add a shadcn/ui component to src/components/ui

# whole stack
docker compose up --build
```

## Current status and build order

Mark items as they are completed.

- [x] 1. Schema, auth, and accounts in Go, with the OpenAPI spec (TS/Kotlin client generation deferred to steps 5/6)
- [ ] 2. Plaid sync, Sandbox first (moved ahead of CSV by owner)
  - [x] 2a. Plaid client, encrypted tokens, link/unlink Items, linked accounts with balances
  - [x] 2b. Transactions, categories (Plaid PFC v2), shared ingestion pipeline, `/transactions/sync` with cursor, 24h polling + manual sync
  - [x] 2c. Transfer and credit-card-payment handling
  - [x] 2d. Plaid Hosted Link (add + update mode) and real institutions (Production approved)
- [x] 3. Custom categories and merchant categorization rules (CSV import deferred by owner, 2026-11-20)
- [x] 4. Budgets and monthly report endpoints
- [ ] 5. React web app
  - [x] 5a. App shell (sidebar, login, theme), generated API client, Accounts page
  - [ ] 5b. Docker Compose, nginx, and Tailscale deploy
  - [x] 5c. Pages: dashboard, transactions, budgets, reports, categories & rules, settings (from owner's design examples). Done: Dashboard ("Hello, {name}!" with the name set on Profile; account balances in a horizontal row; this month's budget with the top 3 spends; goals; the spending pie; upcoming bills soonest first, late ones flagged; each card opens Budgets, Goals, Reports or Recurring), Reports (pie/treemap, click a category for its transactions, edit a transaction's category and notes there), Transactions (by month, search, category and tag filters, sort by date or amount, edit, tag; select rows to set category or tag or hide them in bulk, confirmed first), tag reports on Reports ("By tag": pick accounts, include cash, total and each account's share; cash entries added there), tags renamed or deleted on Categories, Categories & Rules (create, rename, delete categories; re-point and delete rules), transaction display names, category colors, Profile (formerly Settings: link banks through Plaid Hosted Link, sync, log in again, unlink; default report view; budget alert percent; log out with confirmation), Budgets (live month with pace and projection, alerts at a set percent and 100%, over/under summary, past-month reports, 12-month history; spend by account and savings-rate donuts, income vs spending bars; unbudgeted categories grouped as "Other"; click a category for its transactions)
  - Budget follow-ups (owner's list, 2026-11-20), in order: budget builder (done: `/budgets/builder`; Needs/Wants/Savings groups, income from recurring deposits or typed, 3/6-month averages, 50/30/20 · 70/20/10 · zero-based templates, over-income warning; once budgets exist it opens on them as "Edit budgets", and only picking a template replaces them); recurring payments (done: `/budgets/recurring`; own detection by merchant + interval, no Plaid recurring add-on; bills calendar with paydays; what-if yearly savings; "not a bill"; no cancel/cheaper-plan advice); insights (done: `/budgets/insights`; top 5 categories with month-over-month change, same days for the current month; categories over budget 3+ months in a row; savings rate for the month, 12-month trend, YTD, all time); savings goals tracked from the linked UIF savings account (done: `/budgets/goals`; balance fills goals by priority, funded goals archive automatically, withdrawals flagged, contributions chart; also on the Budgets savings card and the builder's Savings group). "Safe to spend" dropped by owner (2026-11-22): Insights covers the month-to-month overview. All budget follow-ups are done
- [ ] 6. Kotlin Android app (read-heavy first)
- [ ] 7. Biometrics, backups, hardening

## Decisions and open questions

- **Database:** SQLite (`modernc.org/sqlite`), confirmed by owner.
- **Currency:** USD only. No currency column.
- **Balance signs:** liability accounts (credit cards, loans) carry negative balances. See `docs/data-model.md`.
- **Auth:** single password hashed with argon2id (`golang.org/x/crypto`, approved). Opaque bearer session tokens for both web and Android; only the SHA-256 of a token is stored.
- **Web session storage:** the bearer token is kept in `sessionStorage` (owner's choice): signed in per tab, gone after the browser closes. A 401 from the API signs out and clears cached data. httpOnly cookies are a possible step 7 hardening.
- **Hosting:** backend and web on the owner's server, Tailscale-only; browsers and the Android app reach it at the `*.ts.net` HTTPS name. Decided 2026-11-20 after weighing Vercel/GitHub Pages (no added reach, adds CORS/HTTPS/private-network issues).
- **2FA:** deferred to step 7 (hardening). Tailscale-only access is the primary perimeter for now.
- **Plaid networking:** the server is Tailscale-only, so no webhooks and no OAuth redirect URI. Linking uses Plaid **Hosted Link**: Plaid hosts the bank login (including OAuth), and the server polls `/link/token/get` when the client calls complete. Sync is polled. Link uses the Dashboard Link customization named in `PF_PLAID_LINK_CUSTOMIZATION` (blank = "default"); in Production it needs a Data Transparency Messaging use case, or `/link/token/create` fails with `INVALID_LINK_CUSTOMIZATION`.
- **Plaid plan:** pay-as-you-go. Transactions is billed per Item, so one Item per institution is enforced, and Items are removed at Plaid (`/item/remove`) when unlinked. Do not call `/transactions/refresh` (separately billed) without asking.
- **Institutions:** Bank of America, American Express, Chase. All use OAuth through Plaid. Chase requires the Plaid security questionnaire on paid plans; check registration status on the Dashboard's OAuth institutions page.
- **Transactions:** read-only from the bank. Users may edit only category, display name, notes, a hide-from-reports flag, and a tag. Category, tag and hidden can also be set on many transactions at once (bulk edit, confirmed in the client). No split transactions (the app is a dashboard).
- **Tags (owner, 2026-11-25):** one optional tag per transaction (e.g. "New York Trip"), created on the fly by typing a new name, renamed or deleted on the Categories page. A tag's report (Reports page) lists its transactions in the chosen accounts with a total and each account's share, counted like the monthly report, over all dates. The owner can add **cash entries** to a tag (date, amount, description, notes; editable and deletable). Cash entries exist only in tag reports: budgets, monthly reports, insights and the dashboard never count them. See `docs/data-model.md`.
- **Categories:** Plaid personal finance categories, taxonomy v2. The 18 primaries ("Food & Drink") plus owner-created custom categories are selectable; detailed categories are stored but not selectable. Built-in categories can be renamed (owner, 2026-11-25; their original name is kept to reset it, and bank matching uses the Plaid category, never the name) but not deleted, and keep their kind. Every category, built-in included, has an owner-assignable chart color and icon (Google Material Symbols Rounded, picked on the Categories page; owner 2026-11-22). The web app self-hosts a font subset with the ~150 icons its picker offers (`web/src/lib/category-icons.ts`, `web/src/icons.css`); the API stores only the icon name. A custom category can be deleted only once no transactions or rules use it. Show the merchant on each transaction.
- **Settings:** shown on the Profile page (`/profile`; `/settings` redirects), which also links banks and holds the only log out button. App-wide preferences shared by web and Android live in a one-row `settings` table (`GET`/`PATCH /settings`). First setting: `report_view` (`pie` or `treemap`), the monthly report's default chart. `display_name` (migration 16, owner 2026-11-22) is the name the dashboard greets; blank = "Hello!".
- **Font (owner, 2026-11-22):** Oxygen (300/400/700), self-hosted in `web/public/fonts` so browsers never contact Google; 18px root, so the whole UI scales from it.
- **UI direction (owner, 2026-11-20):** grey surfaces instead of flat white in both themes (soft grey light, charcoal dark); red and green as the accent pair (red = spending/over budget, green = income/under budget). Monthly reports offer a pie (donut, category colors) and a treemap (tile size = spending, color = vs budget) that the user can toggle, with the default from `report_view`. Applies to web and Android.
- **Categorization rules:** merchant rules, opt-in per edit (`create_rule` on a transaction edit). A rule matches the same merchant (or, without one, the cleaned bank description) and applies to past and future transactions. Precedence: manual category > rule > bank category. No "contains", amount, or account conditions.
- **Budgets:** monthly, per expense category only. A recurring budget per category that takes effect from a month (past months keep theirs; the first one applies since the beginning; "all months" rewrites history) plus optional one-month overrides. No rollover (owner, 2026-11-20). `0` is a valid budget. Over budget shows "You are $X over budget" with the top over-budget categories; under shows "Congrats! You are $X under budget". Alerts at a percent the owner sets once for every category (default 80%, Profile) and at 100%, in the app only. Categories without a budget are grouped as "Other" on the Budgets page.
- **Budget builder (owner, 2026-11-21):** categories belong to a movable group (Needs, Wants, Savings; defaults set in migration 13). Templates: 50/30/20 and 70/20/10 (= Needs/Wants/Savings), zero-based, or none. A category left blank gets no budget; its spending falls into "Other". Recurring deposits are detected server-side (`internal/recurring`) and suggested as income; the chosen income and template are saved in `settings`. Saving over income is allowed with a warning. See `docs/data-model.md`.
- **Savings goals (owner, 2026-11-21):** named goals with a target and optional target month, funded by the linked savings account's balance (never entered by hand), filled in priority order. A goal is archived automatically once funded and its money stays set aside (deleting it frees the money). Withdrawals from savings are flagged and lower progress from the lowest-priority goal up. Contributions = money into savings minus money out; interest is not a contribution. See `docs/data-model.md`.
- **Recurring payments (owner, 2026-11-22):** bills are detected from spending by merchant and interval: weekly, biweekly, monthly, quarterly, twice a year, yearly. They need 3 payments, 2 for yearly. Bills are not stored and can't be added by hand (for now). The owner can mark one "not a bill" (kept in `recurring_dismissals`) and undo it. A bill shows its median amount, tagged "varies" when a payment is more than 10% off. The calendar marks the month's payments paid, due, or late, and also shows paydays, for viewing only (they count in no total). What-if: the client adds up the server's `yearly_cents` for the bills the owner ticks. Goals and Recurring sit under Budgets in the sidebar. See `docs/data-model.md`.
- **Insights (owner, 2026-11-22):** top 5 spending categories with the change from last month (the current month compares the same days of both months); categories over budget 3+ full months in a row (by each month's own budget; unbudgeted ones never count); savings rate = (income - spending) / income for the month, a 12-month trend, year to date, and all time. Computed in Go (`GET /insights`). See `docs/data-model.md`.
- **Budgets page charts (owner, 2026-11-20):** spend by account (donut, total in the middle, owner-chosen account colors), savings (income split into spent and saved, savings rate in the middle; becomes savings goals once those exist), income vs spending by month (bars).
- **Groceries:** its own built-in category (Plaid detailed `FOOD_AND_DRINK_GROCERIES`), split out of Food & Drink. H-E-B, Kroger, Walmart, Aldi, and Target are grocery merchants (rules, migration 10).
- **Reports:** amounts are positive cents. Pending transactions count. A transaction belongs to the month of its `date`. Net savings = income - spending; net cash flow = net savings + received from people (money sent out is already spending).
- **CSV import:** deferred by owner (2026-11-20). All accounts (BofA checking, Amex Blue Cash Preferred, Chase Freedom Unlimited) are within Plaid's 730-day history.
- **Pending → posted:** the posted transaction inherits the user's edits (tag included) from the pending one.
- **Removed by the bank:** keep the transaction, flag it (`removed_at`), and hide it from lists and reports. Never delete.
- **Refunds:** positive amounts that offset spending in their category (not hidden, not income).
- **Transfers:** categories have a kind (`expense`, `income`, `transfer`). Transfers between the owner's own linked accounts are paired automatically (opposite amounts, different accounts, within 5 days) and never counted. Credit-card spending counts at purchase, by category; a card payment paired with its linked card is an internal transfer. An unpaired card payment or transfer out of checking/savings (the other account isn't linked) is spending, in its own category (e.g. "Credit Card Payment"); linking that account later pairs it and it stops counting. The user overrides by changing the category.
- **Loan payments** (car, mortgage, student loan) are spending, like rent and utilities.
- **Zelle/Venmo to or from people:** money sent is spending (category "Transfer Out" unless recategorized; owner decision, 2026-11-20). Money received is not income but counts in net cash flow (`transfer_external`). `sent_to_people_cents` stays in the API and is always 0.
- **History:** request the maximum 730 days when an Item is created (cannot be changed later).
- **Sync:** poll every 24h (`PF_PLAID_SYNC_INTERVAL`) plus a manual sync endpoint. No webhooks.
- **Token encryption key:** `PF_TOKEN_ENCRYPTION_KEY`, generated and held by the owner. Losing it means re-linking banks; include it in backups (step 7).
