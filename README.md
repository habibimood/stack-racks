<p align="center">
  <img src="images/StackRacks_Icon+Text.png" alt="Stack Racks" width="320">
</p>

# Stack Racks

A self-hosted, single-user personal finance tracker in the spirit of Monarch Money. It pulls transactions from your checking, savings, and credit card accounts through Plaid into one place, and gives you budgets, savings goals, recurring bills, and monthly reports across every account.

It runs on your own hardware and is reachable only over [Tailscale](https://tailscale.com), from a React web app and a native Android app.

> **License:** [PolyForm Noncommercial 1.0.0](LICENSE). You may use, fork, and modify it for any noncommercial purpose, including running it for yourself and your household. You may not sell it or offer it as a commercial product or service. This makes the project *source-available*, not OSI open source.

## Contents

- [Features](#features)
- [How it fits together](#how-it-fits-together)
- [Installation](#installation)
- [Setting up Plaid](#setting-up-plaid)
- [Setting up Tailscale](#setting-up-tailscale)
- [The Android app in Android Studio](#the-android-app-in-android-studio)
- [Local development](#local-development)
- [Configuration reference](#configuration-reference)
- [Security](#security)
- [Contributing](#contributing)

## Features

- **Bank sync through Plaid:** checking, savings, and credit cards, with up to two years of history and a sync every 24 hours (or on demand).
- **One transaction list** across all accounts: search, filter by category or tag, sort, edit, and bulk-edit.
- **No double counting:** transfers and card payments between your linked accounts are paired and left out of spending.
- **Categories and rules:** Plaid's categories plus your own, with colors and icons. Merchant rules categorize past and future transactions.
- **Budgets:** monthly budgets per category, a budget builder (50/30/20, 70/20/10, zero-based), alerts, and 12-month history.
- **Savings goals** funded from your linked savings account's balance.
- **Recurring bills** detected automatically, with a calendar and paydays.
- **Reports and insights:** monthly reports (donut or treemap), tag reports (e.g. a trip, with cash entries), top categories, and savings rate.
- **Android app** with fingerprint sign-in and notifications for budgets, bills, new transactions, and banks that need a new login.

Not included: multiple users, investments, net worth, multi-currency (USD only), and split transactions.

## How it fits together

| Part | Stack |
| --- | --- |
| Backend | Go (`chi`, `sqlc`, `goose`), SQLite via `modernc.org/sqlite` (no CGO) |
| API contract | OpenAPI (`docs/openapi.yaml`), with generated TypeScript and Kotlin clients |
| Web | React, Vite, TypeScript, TanStack Query, shadcn/ui (Tailwind CSS), Recharts |
| Android | Kotlin, Jetpack Compose (Material 3), Hilt, Retrofit, WorkManager, BiometricPrompt |
| Bank sync | Plaid Transactions through Hosted Link, polled (no webhooks) |
| Deploy | Docker Compose: backend, nginx (web app and `/api` proxy), and a Tailscale sidecar for HTTPS |

```
phone / browser ──tailnet──▶ tailscale container (HTTPS) ──▶ nginx ──/api──▶ Go backend ──▶ SQLite
                                                                                └──▶ Plaid API
```

Nothing is exposed to the internet or your LAN. Plaid webhooks and OAuth redirects aren't needed: linking uses Plaid's Hosted Link page, and the server polls Plaid for new transactions.

```
backend/    Go API server, migrations, SQL queries
web/        React web app (and the nginx config that serves it)
android/    Kotlin Android app
docs/       OpenAPI spec, data model, deploy and security notes
tailscale/  Tailscale serve config for the sidecar container
```

## Installation

This runs the whole stack with Docker Compose on an always-on Linux machine: a mini PC, a NAS, or a VM. More detail is in [`docs/deploy.md`](docs/deploy.md).

**You need:**

- A Linux machine with [Docker Engine](https://docs.docker.com/engine/install/) and the Compose plugin (2 CPUs, 2 GB RAM, and 20 GB disk is plenty). Encrypt its disk: the database is not encrypted.
- A Tailscale account ([below](#setting-up-tailscale)).
- Plaid API keys ([below](#setting-up-plaid)). Without them the app still runs, but bank sync is off.

**Steps:**

1. Clone the repository on the server:
   ```bash
   git clone https://github.com/habibimood/stack-racks.git
   cd stack-racks
   ```
2. Create your config from the example and lock it down:
   ```bash
   cp .env.example .env
   chmod 600 .env
   ```
3. Edit `.env`:
   - `PF_DB_PATH=./data/finance.db`. Keep it under `./data/` so it lands in the Docker volume. Use a different file name for Sandbox and Production (e.g. `finance-sandbox.db` and `finance-prod.db`).
   - `PF_TOKEN_ENCRYPTION_KEY`: generate it once with `openssl rand -base64 32`, and store a copy in your password manager.
   - `PF_PLAID_ENV`, `PF_PLAID_CLIENT_ID`, `PF_PLAID_SECRET` (see [Setting up Plaid](#setting-up-plaid)).
   - `TS_AUTHKEY` (see [Setting up Tailscale](#setting-up-tailscale)).
4. Build and start everything:
   ```bash
   docker compose up -d --build
   docker compose ps          # backend should be "healthy"
   ```
5. Set the login password (at least 12 characters). It is read from stdin, so it isn't echoed or saved in your shell history:
   ```bash
   read -rs PW && printf '%s\n' "$PW" | docker compose exec -T backend server set-password; unset PW
   ```
6. Open `https://stack-racks.<your-tailnet>.ts.net` from any device on your tailnet and sign in. On the server itself, `http://127.0.0.1:8081` also works.
7. Go to **Profile → Link a bank** to connect your first account.

**Updating:** `git pull && docker compose up -d --build`. Database migrations run automatically when the backend starts.

**Backups:** there is no built-in backup yet. Back up the `stack-racks_data` Docker volume (the database) and your `.env` (it holds the encryption key), and keep them apart.

## Setting up Plaid

Stack Racks uses [Plaid](https://plaid.com) to read your accounts and transactions. You need your own Plaid account; the app talks to Plaid directly from your server.

### 1. Sandbox (free, fake data)

Start here to try the app with no real bank.

1. Sign up at [dashboard.plaid.com](https://dashboard.plaid.com/signup).
2. Under **Developers → Keys**, copy your `client_id` and the **Sandbox** secret.
3. In `.env`:
   ```
   PF_PLAID_ENV=sandbox
   PF_PLAID_CLIENT_ID=<client_id>
   PF_PLAID_SECRET=<sandbox secret>
   PF_DB_PATH=./data/finance-sandbox.db
   ```
4. Restart (`docker compose up -d`), then **Profile → Link a bank**. Plaid's page opens in a new tab. Pick any bank and sign in with `user_good` / `pass_good`. Back in the app, the accounts appear and transactions sync.

### 2. Production (your real banks)

Production access is billed. Stack Racks is built for the **pay-as-you-go** plan with the **Transactions** product, which is billed per linked institution (an "Item") per month. To keep costs down, the app allows one Item per institution, removes the Item at Plaid when you unlink it, and never calls the separately billed `/transactions/refresh`. Check Plaid's current pricing before you start.

1. In the Plaid Dashboard, request **Production** access and complete your company and application profile. For personal use, describe the app honestly as a personal finance dashboard for your own accounts.
2. **Data Transparency Messaging.** Under **Link → Link customization**, edit the customization named `default` (or make your own and put its name in `PF_PLAID_LINK_CUSTOMIZATION`). Under Data Transparency Messaging, choose the use cases that fit (e.g. personal finance management / budgeting). Without this, linking fails in Production with `INVALID_LINK_CUSTOMIZATION`.
3. **OAuth banks.** Large US banks (Chase, Bank of America, American Express, and others) sign in through OAuth on the bank's own site. Check the Dashboard's OAuth institutions page for each bank's registration status. Some, such as Chase, also need Plaid's security questionnaire to be completed. Hosted Link handles the OAuth redirect itself, so you don't need a public redirect URI.
4. Copy the **Production** secret and update `.env`:
   ```
   PF_PLAID_ENV=production
   PF_PLAID_SECRET=<production secret>
   PF_DB_PATH=./data/finance-prod.db
   ```
   Use a **new database file**. The server refuses to start if the database holds banks linked in a different Plaid environment, so Sandbox and real data never mix.
5. Restart and link your banks from **Profile**. The first link pulls up to 730 days of history (the maximum, and it can't be changed later).

**When a bank needs a new login** (expired consent, changed password), the app shows it on Profile and, on Android, as a notification. Use **Log in again** to fix it with Plaid's update mode. No re-linking is needed.

**Keep `PF_TOKEN_ENCRYPTION_KEY` safe.** Plaid access tokens are encrypted with it. If you lose it you must link every bank again (no transactions are lost). If it leaks together with the database, your Plaid tokens are exposed.

## Setting up Tailscale

[Tailscale](https://tailscale.com) puts your server and your devices on a private network (a "tailnet") and gives the server a real HTTPS name like `https://stack-racks.tail1234.ts.net`. The Compose stack runs Tailscale as a container, so you don't install anything on the server for it.

1. **Create an account** at [login.tailscale.com](https://login.tailscale.com). The free Personal plan is enough.
2. **Turn on MagicDNS and HTTPS.** In the admin console, under **DNS**, enable **MagicDNS**, then under **HTTPS Certificates** click **Enable HTTPS**. The app's HTTPS address depends on this.
3. **Create an auth key.** Go to **Settings → Keys → Generate auth key**. Leave *Reusable* and *Ephemeral* off. Put it in `.env` as `TS_AUTHKEY=tskey-auth-...`.
4. **Start the stack** (`docker compose up -d --build`). The `tailscale` container joins your tailnet as `stack-racks`, and `tailscale/serve.json` serves HTTPS on port 443 to nginx. Funnel (public internet access) is explicitly off. Check it with `docker compose logs tailscale`.
5. **Tidy up.** In the admin console's **Machines** list, open `stack-racks` and choose **Disable key expiry**, so it doesn't fall off the tailnet after 180 days. You can now delete `TS_AUTHKEY` from `.env`: the login is kept in the `tailscale-state` volume.
6. **Add your devices.** Install Tailscale on your computer and phone ([downloads](https://tailscale.com/download)) and sign in with the same account. Then open `https://stack-racks.<your-tailnet>.ts.net`. The first request can take a few seconds while the certificate is issued.

To use a different name, change `hostname:` under the `tailscale` service in `docker-compose.yml`. If others share your tailnet, use Tailscale [access controls](https://tailscale.com/kb/1018/acls) so only your devices can reach `stack-racks`.

## The Android app in Android Studio

The Android app is built from source. There is no Play Store listing.

### Prerequisites

- **[Android Studio](https://developer.android.com/studio)**, a current stable release. It bundles the JDK (17+) that Gradle needs.
- A phone on **Android 11 or newer**, or an emulator.
- The **Tailscale app** on the phone, signed in to your tailnet (for the deployed server).

### Open and build

1. In Android Studio choose **File → Open** and select the **`android/`** folder (not the repository root).
2. Let Gradle sync. If Android Studio asks to install a missing SDK platform or build tools, accept. It creates `android/local.properties` with your SDK path (this file is gitignored).
3. The API client is generated from `docs/openapi.yaml` on every build (into `android/api/build`, never committed), so the first build takes a little longer.
4. Pick the **app** run configuration and a device, then press **Run**. The debug build installs as `com.stackracks.app.debug`, alongside a release build if you have one.

From a terminal (in `android/`): `./gradlew :app:assembleDebug` (`.\gradlew.bat` on Windows) builds, `:app:testDebugUnitTest` runs the tests, and `:app:lintDebug` runs lint.

### Connect it to a server

The login screen asks for the **server address** and your password.

- **Your deployed server:** enter `https://stack-racks.<your-tailnet>.ts.net` with Tailscale connected on the phone. This works for debug and release builds.
- **A backend on your development PC:** the debug build defaults to `http://127.0.0.1:8080` and allows plain HTTP only to `127.0.0.1` and `localhost`. Run the backend on your PC ([Local development](#local-development)) and forward the phone's port to it over USB, so nothing is opened on your network:
  1. On the phone, enable **Developer options → USB debugging** and plug it in (or start an emulator from Android Studio's **Device Manager**).
  2. Run `adb reverse tcp:8080 tcp:8080`, or on Windows `powershell -ExecutionPolicy Bypass -File android\adb-reverse.ps1`. Do it again after each reconnect.

### Install a release build on your phone

Release builds are smaller, require HTTPS, and need to be signed with your own key.

1. **Build → Generate Signed App Bundle or APK → APK → Next.**
2. Under *Key store path*, choose **Create new…** and make a keystore. Store it **outside the repository** and keep the passwords in your password manager: you need the same key for every future update. (`*.jks` and `*.keystore` are gitignored anyway.)
3. Choose the **release** variant and **Create**. The APK lands in `android/app/release/`.
4. Install it with `adb install android/app/release/app-release.apk`, or copy it to the phone and open it (allow installs from that app when Android asks).

On first sign-in the app offers fingerprint sign-in, and on Android 13+ it asks for notification permission. Notification types can be switched off in **Settings → Profile**.

## Local development

The details and conventions are in [`CLAUDE.md`](CLAUDE.md) and [`SKILLS.md`](SKILLS.md). They are written for both human contributors and AI coding agents.

**Requirements:** Go (see `backend/go.mod`), Node.js 24, Android Studio (for `android/`), and optionally Docker.

```bash
# Backend (from backend/). Reads .env from the repo root or backend/.
cp ../.env.example ../.env                  # Plaid keys optional; with them, PF_TOKEN_ENCRYPTION_KEY is required
printf '%s\n' 'a-long-dev-password' | go run ./cmd/server set-password
go run ./cmd/server                         # http://127.0.0.1:8080
go test ./...
go vet ./...
sqlc generate                               # after editing internal/db/queries/*.sql or migrations

# Web (from web/)
npm install
npm run dev                                 # http://localhost:5173, proxies /api to 127.0.0.1:8080
npm test
npm run lint
npm run build
npm run generate:api                        # after editing docs/openapi.yaml
```

On Windows PowerShell, pipe the password the same way: `"a-long-dev-password" | go run ./cmd/server set-password`.

`docs/openapi.yaml` is the source of truth for the API. Change it first, then regenerate the clients. Never hand-edit generated code.

## Configuration reference

All settings are environment variables, read from `.env`. See [`.env.example`](.env.example) for comments.

| Variable | Default | Purpose |
| --- | --- | --- |
| `PF_DB_PATH` | `./data/finance.db` | SQLite file. One per Plaid environment. |
| `PF_LISTEN_ADDR` | `127.0.0.1:8080` | API listen address (Compose overrides it inside the container). |
| `PF_SESSION_TTL` | `720h` | Maximum session length. |
| `PF_SESSION_IDLE_TIMEOUT` | `336h` | A session unused for this long ends (`0` = off). |
| `PF_PLAID_ENV` | `sandbox` | `sandbox` or `production`. |
| `PF_PLAID_CLIENT_ID`, `PF_PLAID_SECRET` | | Plaid keys. Leave blank to disable bank sync. |
| `PF_PLAID_LINK_CUSTOMIZATION` | `default` | Plaid Link customization name. |
| `PF_TOKEN_ENCRYPTION_KEY` | | Base64 32-byte key that encrypts Plaid tokens at rest. |
| `PF_PLAID_SYNC_INTERVAL` | `24h` | How often to pull transactions (minimum `1h`). |
| `TS_AUTHKEY` | | Tailscale auth key for the first start of the `tailscale` container. |

## Security

- Reachable only over your tailnet. There is no public port, and Tailscale Funnel is off.
- One password, hashed with argon2id, with growing lockouts after failed attempts. Sessions are random tokens stored as SHA-256 hashes, with a maximum age, an idle timeout, and "Log out everywhere".
- Plaid access tokens are encrypted at rest (AES-GCM) and never returned by the API. Bank credentials never touch the server: you sign in on Plaid's page.
- Logs never contain tokens, passwords, account numbers, or transaction details.
- Containers run as non-root on read-only filesystems with all capabilities dropped. nginx sends a strict Content-Security-Policy.
- Android: tokens and the optional saved password are encrypted with Keystore keys, screenshots are blocked, and app backups are off.

What you are responsible for (disk encryption, `.env`, the encryption key, a lost phone) is in [`docs/security.md`](docs/security.md). To report a vulnerability, use GitHub's private vulnerability reporting on this repository rather than a public issue.

## Contributing

Bug reports and pull requests are welcome. Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) first. Stack Racks is deliberately single-user and self-hosted, so features that add multi-user accounts or public hosting are out of scope.

## Acknowledgements

Bank data by [Plaid](https://plaid.com). Private networking by [Tailscale](https://tailscale.com). Fonts: [Oxygen](https://fonts.google.com/specimen/Oxygen) (SIL OFL 1.1) and [Material Symbols](https://github.com/google/material-design-icons) (Apache 2.0), self-hosted; their licenses are in `web/public/fonts`.
