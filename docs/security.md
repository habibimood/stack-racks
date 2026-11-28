# Security

What protects the money data in Stack Racks, and what the owner has to do. Single user, self-hosted, reachable only over Tailscale (see `CLAUDE.md`).

## What the code does

**Network**
- The API listens on `127.0.0.1` (or the Tailscale interface). It is never exposed to the internet or the LAN.
- Android debug builds allow plain http only to `127.0.0.1` / `localhost` (through `adb reverse`). Release builds require HTTPS (`tailscale serve`).

**Login and sessions**
- One password, hashed with argon2id. `server set-password` replaces it and signs out every device.
- Failed logins lock out for longer and longer after a few tries.
- Sessions are random bearer tokens. The server stores only their SHA-256 hash.
- A session ends after `PF_SESSION_TTL` (default 30 days), or after `PF_SESSION_IDLE_TIMEOUT` unused (default 14 days; `0` turns it off).
- **Log out everywhere** (web Profile, Android Settings) ends every session on every device.
- No 2FA (owner, 2026-11-26). Tailscale is the outer wall.

**API responses**
- `Cache-Control: no-store`, so balances and transactions are never cached.
- `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`.
- nginx adds the page headers for the web app's own files (`web/nginx/security-headers.conf`): a Content-Security-Policy (scripts, styles, and fonts from the app only; images also from https for merchant logos), `X-Frame-Options: DENY`, nosniff, no-referrer, and a Permissions-Policy.

**Containers** (`docker-compose.yml`, `docs/deploy.md`)
- The backend container publishes no port; only nginx reaches it. nginx listens on `127.0.0.1` of the server, and `tailscale serve` adds HTTPS for the tailnet.
- The backend runs as a non-root user on a read-only filesystem with every Linux capability dropped; only the `data` volume is writable.
- `.env` is passed in at run time and kept out of the images (`.dockerignore`).
- Behind nginx every request comes from the same address, so the login lockout counts all failed logins together.
- nginx keeps no access log for `/api`.

**Logs** (CLAUDE.md rule 3)
- Request logs hold the method, route pattern, status, and time. They never hold headers, query strings, or bodies.
- Error messages carry IDs and counts only, never names, amounts, or tokens.
- `TestLogsContainNoSecretsOrFinancialData` and the per-feature log tests check this.

**Plaid**
- Access tokens are encrypted with `PF_TOKEN_ENCRYPTION_KEY` (AES-GCM) and never returned by the API.

**Web app**
- The session token sits in `sessionStorage` (owner's choice): one tab, gone when the browser closes. A 401 signs out and clears cached data.

**Android**
- The session token is encrypted with an Android Keystore key.
- With fingerprint sign-in turned on, the password is saved under a second Keystore key. That key needs a fingerprint, face, or screen lock for every use, and Android deletes it if fingerprints or faces change. Logging out deletes the saved password.
- No app backups. `FLAG_SECURE` blocks screenshots and the recent-apps preview. No HTTP logging.
- Notifications show amounts, so they are private on the lock screen: it shows only "Stack Racks: New alert" until the phone is unlocked.
- The background alert check (every 6 hours, `GET /alerts`) uses the saved session, so it counts as use: a phone that keeps checking never reaches the idle timeout. The 30-day session limit still applies (owner, 2026-11-27).

## What the owner does

1. **Encrypt the server's disk.** SQLite files are not encrypted, so anyone holding the disk can read them. On the server, encrypt the Debian VM's disk ("encrypted LVM" in the Debian installer, or an encrypted Proxmox storage pool). On the Windows PC, turn on BitLocker for the drive with `PF_DB_PATH`: Settings, Privacy & security, Device encryption (or BitLocker on Pro). Keep recovery keys somewhere other than that machine.
2. **Keep `.env` private.** It holds the Plaid secret and `PF_TOKEN_ENCRYPTION_KEY`. It is gitignored. Don't copy it anywhere that syncs to the cloud unencrypted.
3. **Keep `PF_TOKEN_ENCRYPTION_KEY` safe.** Store it in a password manager. Losing it means linking the banks again; leaking it with the database exposes the Plaid tokens. (Backups: step 7c, after the home server is set up.)
4. **Lost or stolen phone:** use Log out everywhere from the web, then `server set-password` so a saved password on the phone stops working.
5. **Run the scans now and then** (commands in `CLAUDE.md`): `govulncheck` for Go, `npm audit` for the web app, Android lint.
