# Deploy

How Stack Racks runs on the home server (step 5b). Two containers from one `docker-compose.yml`:

| Container | Built from | What it does |
|---|---|---|
| `backend` | `backend/Dockerfile` (Go → Alpine) | The API. No published port: only `web` can reach it. The SQLite file lives in the `data` volume. |
| `web` | `web/Dockerfile` (Node build → nginx) | Serves the React app and proxies `/api` to `backend`, so the browser sees one origin. Listens on `127.0.0.1:8081` of the host only. |

`tailscale serve` on the host puts HTTPS in front of `127.0.0.1:8081`, so the app is reachable only from devices on the tailnet, at `https://<machine>.<tailnet>.ts.net`.

```
phone / browser ──tailnet──▶ tailscale serve (HTTPS) ──▶ 127.0.0.1:8081 nginx ──/api──▶ backend:8080 ──▶ /app/data/*.db
```

## Server layout (owner, 2026-11-28)

Proxmox VE on Debian. Docker runs in **one Debian VM** on Proxmox (Docker inside a VM is the supported setup; inside an LXC container it needs extra settings). Below, "the server" means that VM.

## First setup

1. **Create the VM** in Proxmox: Debian (stable), 2 vCPU, 2 GB RAM, 20 GB disk is plenty. Encrypt the disk (choose "encrypted LVM" in the Debian installer, or use an encrypted Proxmox storage pool); see `docs/security.md`.
2. **Install Docker Engine** from Docker's apt repository (docs.docker.com, "Install Docker Engine on Debian"). Add your user to the `docker` group.
3. **Get the code:** `git clone` the repo into your home folder.
4. **Create `.env`** next to `docker-compose.yml` from `.env.example`. Copy it over from the PC (e.g. `scp`), never through a cloud folder. In the container:
   - `PF_DB_PATH` must stay under `./data/` (e.g. `./data/finance-prod.db`) so it lands in the volume.
   - `PF_LISTEN_ADDR` is ignored: Compose sets `0.0.0.0:8080` inside the container.
   - `chmod 600 .env`.
5. **Start it:** `docker compose up -d --build`, then `docker compose ps` should show both containers `healthy`.
6. **Set the password** (it isn't echoed or kept in shell history):
   ```bash
   read -rs PW && printf '%s\n' "$PW" | docker compose exec -T backend server set-password; unset PW
   ```
7. **Tailscale** (pending: owner is choosing where it runs). Default: install Tailscale in this VM, `sudo tailscale up`, then `sudo tailscale serve --bg 8081`. HTTPS certificates must be enabled for the tailnet (admin console, DNS, HTTPS Certificates).
8. **Point the clients** at `https://<machine>.<tailnet>.ts.net`: the web app in a browser on the tailnet, and the Android app's login screen.

## Moving the existing database

The PC's database is in `backend/data/` (or wherever `PF_DB_PATH` points). Stop the server on the PC first, so the file has no `-wal`/`-shm` next to it. Run `docker compose up -d` once so the volume exists, then copy the `.db` file in. The file name must match `PF_DB_PATH`:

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

`docker compose logs -f backend`. Logs hold no secrets or financial data (CLAUDE.md rule 3); nginx keeps no access log for `/api`. Docker keeps at most 3 × 10 MB per container.

## Backups

Not set up yet (step 7c). What to back up: the `stack-racks_data` volume (the `.db` file) and `.env` (it holds `PF_TOKEN_ENCRYPTION_KEY`), kept apart.

## Testing the containers on the PC

Docker Desktop, from the repo root. A throwaway env file keeps the real `.env` and database out of it:

```powershell
Set-Content -Encoding ascii $env:TEMP\stack-test.env "PF_DB_PATH=./data/test.db"
$env:PF_ENV_FILE = "$env:TEMP\stack-test.env"; docker compose -p stack-racks-test up -d --build
```

Open `http://127.0.0.1:8081`. Clean up with `docker compose -p stack-racks-test down -v` (also deletes the test volume).
