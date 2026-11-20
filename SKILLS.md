# SKILLS.md

The development playbook: how I want things built in this project. `CLAUDE.md` has the rules and context; this file has the recipes. Edit it freely. When I give a new preference, add it here.

## How to use this file

- Before starting a task, find the matching recipe below and follow it.
- If no recipe fits, propose one in the plan and add it here once approved.
- If a recipe and `CLAUDE.md` disagree, `CLAUDE.md` wins; flag the conflict.

## Recipe: add an API endpoint

1. Update `docs/openapi.yaml` first (path, request, response, errors).
2. Add or update SQL in `backend/` queries and run `sqlc generate`.
3. Implement the handler. Keep handlers thin: parse, validate, call a service function, encode.
4. Put business logic in a service package, not the handler.
5. Return consistent errors (status code, short machine-readable code, human message). No internal details.
6. Write tests: service logic (table-driven) and the handler (httptest).
7. Regenerate the TypeScript and Kotlin clients if the spec changed.

## Recipe: add a database migration

1. Create a new `goose` migration with a descriptive name. Never edit one that has already run.
2. Money columns are `INTEGER` cents. Dates and timestamps follow the conventions in `docs/data-model.md` (`YYYY-MM-DD` dates, RFC 3339 UTC timestamps).
3. Add indexes for the filters the app actually uses (account, date, category).
4. Provide a Down migration only if it is safe; note it if it is not.
5. Run migrations against a fresh database and against a copy with data.
6. Update the sqlc queries and regenerate.

## Recipe: add a CSV bank format

1. Add a format definition (column mapping, date format, sign convention for debits and credits, header rows to skip).
2. Normalize into the shared transaction shape: date, amount in cents (negative = money out), description, account.
3. Run through the shared ingestion pipeline: duplicate detection, transfer detection, auto-categorization.
4. Test with a small anonymized sample file in `backend/testdata/`. Never commit real statements.
5. Test the edge cases: duplicate rows within a file, overlapping date ranges between imports, refunds, and pending vs. posted.

## Recipe: Plaid work

1. Develop and test against Sandbox. Production is approved for real accounts; Sandbox and Production use separate database files (enforced at startup). Never call billed endpoints such as `/transactions/refresh` without asking.
2. Use the transactions sync flow with a stored cursor; poll on a schedule (no webhooks; linking uses Hosted Link).
3. Map Plaid transactions into the same shared shape as CSV and send them through the same pipeline.
4. Handle added, modified, and removed transactions.
5. Store access tokens encrypted; never log them or return them from the API.
6. Never commit credentials. Use `.env`.

## Recipe: add a report

1. Define the report in the OpenAPI spec (inputs: month and optional account filter).
2. Compute it in SQL or Go on the server. Exclude transfers and card payments between *linked* accounts from spending; unpaired money out (unlinked card, Zelle sent) is spending (see `internal/transfers`).
3. Test with a small fixture that includes a transfer, a card payment, a refund, a hidden transaction, and a removed transaction. (Split transactions are not supported.)
4. Clients render the response; no calculation in the UI.

## Recipe: add a web screen

1. Use the generated TypeScript client and TanStack Query for data. No hand-written fetch calls. Add a query hook in `web/src/api/queries.ts` (`useQuery` around `unwrap(api.GET(...))`). If the endpoint changed, update `docs/openapi.yaml` and run `npm run generate:api`.
2. Handle loading, empty, and error states with `LoadingState`, `EmptyState`, and `ErrorState` from `web/src/components/states.tsx`.
3. Money is formatted from cents at the display edge only, with `formatCents` from `web/src/lib/money.ts`. Never divide cents in components.
4. Build from shadcn/ui components (`npx shadcn@latest add <name>`). Keep files in `src/components/ui/` as shadcn ships them; put app-specific components in `src/components/`.
5. Register the page in `web/src/routes.tsx` with a `handle: { title }` (the top bar and browser tab use it), and in `web/src/components/nav.ts` if it belongs in the sidebar.
6. Keep components small; keep state close to where it is used. Works at phone width (the sidebar becomes a drawer).
7. Charts use Recharts. Turning report JSON into chart data (colors, shares, labels) lives in `web/src/lib/report-chart.ts`, never money math. Lazy-load chart-heavy pages in `routes.tsx` to keep the first bundle small.
8. Add a test for non-trivial logic. Tests mock the network with `serve()` from `web/src/test/fetch-mock.ts`.

## Recipe: add an Android screen

1. Use the generated Kotlin client. Keep the ViewModel as the single source of UI state.
2. Compose screens are stateless where possible; state is hoisted.
3. Handle loading, empty, and error states.
4. Store tokens with the Android Keystore; never in plain preferences.
5. Android starts read-heavy (dashboard, transactions, reports, recategorize). CSV import stays web-only.

## Testing

- Backend: table-driven tests for logic, `httptest` for handlers, a real in-memory SQLite database for queries rather than mocks.
- Money logic (budgets, reports, transfer detection) needs thorough tests. Include edge cases: zero, negative, refunds, rounding.
- Run the full relevant test suite before saying a task is done, and report what was run.

## Commits and branches

- Small commits, one logical change each.
- One branch per feature, named `feat/`, `fix/`, or `chore/` plus 3 words or fewer. `main` is protected; changes land through PRs.
- Message format: `feat:`, `fix:`, or `chore:` plus a short imperative subject (`feat: add account balance endpoint`), a body only when the why is not obvious.
- Do not commit generated build output, `.env`, database files, or real financial data.

## Definition of done

- Behavior works and is tested; tests were actually run.
- OpenAPI spec and generated clients are in sync.
- No secrets, tokens, or financial data in code, logs, or fixtures.
- `CLAUDE.md` status and `docs/` updated if anything changed.
- A short summary of what changed, what was verified, and what was not.

## My preferences

Add rules here as I give them. Examples to replace:

- Code style: (e.g. error handling pattern, naming, comment style)
- Folder conventions: (e.g. package layout inside `backend/`)
- UI preferences (2026-11-20): grey surfaces, never flat white (soft grey light theme, charcoal dark theme); green and red are the accent pair (`text-positive` / `text-negative`: income or under budget vs. spending or over budget). Category charts use each category's own `color`. Monthly reports toggle between a donut (total in the center, category list beside or below) and a treemap heatmap (size = amount, color = vs. budget); the default view is the server `report_view` setting. Inspiration: a donut expense-tracker layout and a market treemap heatmap.
- Anything I do not want Claude to do:
