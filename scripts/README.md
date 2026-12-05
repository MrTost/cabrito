# Deploy scripts

Systemd units and an installer for running cabrito and formiga as services,
plus the steps to set both up on a fresh box (or add formiga to a box that
already runs cabrito).

## Layout

- `systemd/cabrito.service` / `cabrito.path` / `cabrito-restart.service` — the
  proxy. `cabrito.path` watches the binary and restarts the service whenever a
  deploy replaces it.
- `systemd/cabrito-formiga.service` / `cabrito-formiga.path` /
  `cabrito-formiga-restart.service` — the background task scheduler. Same
  binary as cabrito, invoked with a `formiga` argument (see
  `backend/main.go`); same watch-and-restart pattern. The service runs through
  `bin/run-formiga.sh` (installed to `cabrito-bin/` by the installer), which
  exports the `PPV_*` env vars the ppv task needs.
  Renamed from `formiga.*` on 2026-12-05: the old names collided with a
  hand-made `cabrito-formiga.*` family on the QA box, and two families
  watching the same binary path fight over formiga's ports on every deploy —
  the env-less old one could win and silently break ppv re-resolution.
  `install-services.sh` removes any leftover `formiga.*` units automatically.
- `bin/run-formiga.sh` — formiga's env wrapper (PPV_HELPER/PPV_NODE/PPV_CHROME).
- `install-services.sh` — copies those units into `/etc/systemd/system`,
  reloads systemd, and enables + starts them. Safe to re-run.

## One-time box setup

1. **Checkout + build pipeline**: set up git-push-to-deploy as described in
   `docs/ROADMAP.md` ("QA deployment") — a bare repo with a `post-receive`
   hook that checks out `main` into `.../cabrito-app`, builds `backend` with
   `go build`, and drops the binary at `.../cabrito-bin/cabrito-server`. This
   one binary serves both roles; nothing extra to build for formiga.

2. **`backend/config.json`** (gitignored, create by hand on the box):
   ```json
   {
     "database_url": "postgresql://user:pass@localhost:5432/cabrito?sslmode=disable",
     "formiga_grpc_addr": "localhost:9090"
   }
   ```
   `formiga_grpc_addr` defaults to `localhost:9090` if omitted — only set it
   if you need a different port. It's loopback-only; never expose it.

3. **Frontend**: the deploy hook builds the Angular app on the box itself
   (Node 22 in user space at `~/node-v22`, since 2026-12-05 — the system
   Node is too old for Angular 22). A frontend build failure doesn't block
   the backend deploy: the previous `webapp/` output stays in place. On a
   fresh box, install Node 22 the same way:
   ```bash
   curl -sfLO https://nodejs.org/dist/v22.22.3/node-v22.22.3-linux-x64.tar.xz
   tar -xJf node-v22.22.3-linux-x64.tar.xz -C ~ && mv ~/node-v22.22.3-linux-x64 ~/node-v22
   ```
   (The hook's PATH puts `~/node-v22/bin` first; `npm ci` + `ng build` run
   from `cabrito-app/frontend` and output into `backend/webapp/`, which
   `go:embed` then bundles.)

4. **Push**: `./deploy-qa.sh` (or `git push <remote> main` directly). The
   `schema_migrations`-tracked migrations, including formiga's tables, apply
   automatically the first time either binary starts.

5. **Scraper site config** (gitignored, not part of any migration — which
   sites formiga's scraper tasks crawl isn't committed): seed
   `cabrito.formiga_scrape_site` by hand from `backend/.secret/scrape-sites.sql`
   on your own machine, e.g.:
   ```bash
   psql "$DATABASE_URL" -f backend/.secret/scrape-sites.sql
   ```
   Skip this if the box doesn't run any scraper tasks yet.

6. **Install the services** (needs root — the deploy account intentionally
   has none):
   ```bash
   cd /path/to/cabrito-app   # the checked-out repo on the box
   sudo scripts/install-services.sh            # both cabrito and cabrito-formiga
   # or just one, e.g. when adding formiga to a box that already runs cabrito:
   sudo scripts/install-services.sh cabrito-formiga
   ```

## Verifying

```bash
systemctl status cabrito.service cabrito-formiga.service
curl -s localhost:8080/api/live/playlist.m3u8 -o /dev/null -w '%{http_code}\n'   # cabrito
curl -s localhost:8080/api/formiga/tasks                                        # formiga, via cabrito's gRPC client
```

## Redeploying later

`git push <remote> main` rebuilds the binary *and* the frontend (the hook
runs `npm ci && npm run build` before `go build`; see step 3); `cabrito.path`
and `cabrito-formiga.path` each notice the new binary and restart their own
service — no need to re-run `install-services.sh` unless a unit file itself
changed.
