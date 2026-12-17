# Deploy

How Stack Racks runs on a home server. Three containers from one `docker-compose.yml`:

| Container | Built from | What it does |
|---|---|---|
| `backend` | `backend/Dockerfile` (Go → Alpine) | The API. No published port: only `web` can reach it. The SQLite file lives in the `data` volume. |
| `tailscale` | `tailscale/tailscale` image | Joins your tailnet as `stack-racks` and serves HTTPS at `https://stack-racks.<tailnet>.ts.net` (`tailscale/serve.json`), proxied to nginx. Also publishes nginx on `127.0.0.1:8081` of the host, for that machine only. |
| `web` | `web/Dockerfile` (Node build → nginx) | Serves the React app and proxies `/api` to `backend`, so the browser sees one origin. Shares the `tailscale` container's network. |

```
phone / browser ──tailnet──▶ tailscale container (HTTPS :443) ──▶ nginx :80 ──/api──▶ backend:8080 ──▶ /app/data/*.db
```

Nothing is reachable from the internet or your LAN: only devices signed in to your tailnet, plus `127.0.0.1:8081` on the server itself.

## Requirements

- A Linux machine that stays on (a mini PC, a NAS, or a VM; 2 CPUs, 2 GB RAM and 20 GB disk is plenty). Encrypt its disk; see `docs/security.md`. If it is a VM, Docker in a full VM is simpler than Docker in an LXC container.
- Docker Engine with the Compose plugin (docs.docker.com, "Install Docker Engine").
- A Tailscale account (free personal plan) with MagicDNS and HTTPS certificates turned on. See the README's Tailscale section.
- Plaid keys if you want bank sync. See the README's Plaid section.

## First setup

1. **Get the code:** `git clone` the repo onto the server.
2. **Create `.env`** next to `docker-compose.yml` from `.env.example` (`cp .env.example .env`, then `chmod 600 .env`). Inside the containers:
   - `PF_DB_PATH` must stay under `./data/` (e.g. `./data/finance-prod.db`) so it lands in the volume.
   - `PF_LISTEN_ADDR` is ignored: Compose sets `0.0.0.0:8080` inside the container.
   - `TS_AUTHKEY` is a Tailscale auth key (README, Tailscale section).
3. **Start it:** `docker compose up -d --build`, then `docker compose ps`. `backend` should show `healthy`.
4. **Set the password** (at least 12 characters; it isn't echoed or kept in shell history):
   ```bash
   read -rs PW && printf '%s\n' "$PW" | docker compose exec -T backend server set-password; unset PW
   ```
5. **Check Tailscale:** `docker compose logs tailscale` should show the machine logged in, and `stack-racks` appears in the Tailscale admin console. Turn off key expiry for that machine there, so it doesn't drop off the tailnet after 180 days. You can now clear `TS_AUTHKEY` from `.env`: the `tailscale-state` volume keeps the login.
6. **Open it:** `https://stack-racks.<tailnet>.ts.net` from any device on your tailnet (the first request can take a few seconds while the certificate is issued). Use the same address on the Android app's login screen.

To use another machine name, change `hostname:` under the `tailscale` service.

## Moving an existing database

If you ran the backend directly (e.g. `go run ./cmd/server` during development), its database is wherever `PF_DB_PATH` pointed. Stop that server first, so the file has no `-wal`/`-shm` next to it. Run `docker compose up -d` once so the volume exists, then copy the `.db` file in. The file name must match `PF_DB_PATH`:

```bash
docker compose stop backend
docker compose cp ./finance-prod.db backend:/app/data/finance-prod.db
# The backend container drops every capability, so even root can't chown in it;
# fix ownership from a plain container, and drop the empty database's WAL files.
docker run --rm -v stack-racks_data:/d alpine:3 sh -c \
  'rm -f /d/finance-prod.db-wal /d/finance-prod.db-shm; chown 10001:10001 /d/finance-prod.db; chmod 600 /d/finance-prod.db'
docker compose start backend
```

`docker compose logs backend` should show `plaid sync complete` for each bank. (On Windows PowerShell, put the `docker run` line on one line.)

Bring `PF_TOKEN_ENCRYPTION_KEY` with it (same `.env` values), or the linked banks must be linked again.

## Updating

```bash
git pull
docker compose up -d --build
```

Migrations run when the backend starts. `docker image prune` now and then frees space from old builds.

## Logs

`docker compose logs -f backend`. Logs hold no secrets or financial data; nginx keeps no access log for `/api`. Docker keeps at most 3 × 10 MB per container.

## Backups

There is no built-in backup yet. What to back up: the `stack-racks_data` volume (the `.db` file) and `.env` (it holds `PF_TOKEN_ENCRYPTION_KEY`), kept apart. Stop the backend (or use `sqlite3 .backup`) so the copy is consistent.

## Testing the containers locally

From the repo root, a throwaway env file keeps the real `.env` and database out of it. The `tailscale` container needs an auth key to join; without one, nginx is still reachable on `http://127.0.0.1:8081`.

```bash
printf 'PF_DB_PATH=./data/test.db\n' > /tmp/stack-test.env
PF_ENV_FILE=/tmp/stack-test.env docker compose -p stack-racks-test up -d --build
```

```powershell
Set-Content -Encoding ascii $env:TEMP\stack-test.env "PF_DB_PATH=./data/test.db"
$env:PF_ENV_FILE = "$env:TEMP\stack-test.env"; docker compose -p stack-racks-test up -d --build
```

Open `http://127.0.0.1:8081`. Clean up with `docker compose -p stack-racks-test down -v` (also deletes the test volumes).
