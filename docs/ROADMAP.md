# Cabrito Roadmap

Working backlog for the streaming-proxy improvements. No ticket system — this file is
the source of truth for what's planned/in-progress/done. Everything ships to `main`,
no branches.

## Context

- Primary target client: **UHF** on Apple TV (tvOS). UHF supports M3U8, Xtream Codes,
  Plex, Jellyfin, and Emby — starting with **M3U + XMLTV** since Cabrito already
  ingests EPG data from iptv-org and it needs no extra infrastructure. Xtream Codes
  emulation and a Jellyfin/Emby Live TV tuner integration are possible later upgrades,
  not committed yet.
- Claro TV (motivating source) turned out to be MPEG-DASH with Widevine/PlayReady
  (CENC) DRM — confirmed via network inspection of the MPD manifest. Decrypting/
  re-serving that is DRM circumvention and is explicitly out of scope. Claro is
  parked; use AirPlay/mirroring for it in the meantime. All source work targets
  **plain HLS** (token/cookie/query auth is fine — that's what the existing `aranha`
  scraper and proxy already handle).
- Failover model: rely on the HLS "redundant streams" pattern (multiple
  `EXT-X-STREAM-INF` entries for the same channel, one per source) so AVPlayer
  itself fails over mid-playback — no server-side request retrying needed. The
  server's job is just to keep obviously-dead sources out of the master playlist
  for *new* playback sessions.

## Phase 1 — UHF output (M3U + XMLTV)

- [x] Fix `segment.go` always returning `Content-Type: application/vnd.apple.mpegurl`
      for segment bytes — now passes through the upstream response's Content-Type.
- [x] `GET /api/live/playlist.m3u8` — M3U8 playlist of all channels with at least one
      source, each entry pointing at `/api/live/stream/{channelId}/index.m3u8`, with
      `tvg-id`/`tvg-name`/`tvg-logo`/`group-title` populated from existing channel/
      category data (logo omitted if the cached PNG file isn't present).
- [x] `GET /api/live/xmltv.xml` — **channel-only** XMLTV guide (`<channel>` entries
      with display-name + icon, matching the M3U's `tvg-id`). No `<programme>`
      listings yet — there is currently no programme-schedule data anywhere in
      Cabrito (the existing `Epg`/`EpgCategories` handlers are the channel/category
      catalog, not an actual guide). Real schedule ingestion is a separate later
      item, see below.
      Both endpoints validated locally (server run against a seeded test DB,
      responses checked by hand) — still needs a real pass in UHF on an actual
      Apple TV.
- [ ] Manually validate in UHF on an actual Apple TV.

## Maintenance

- [x] Pin Postgres to `postgres:18` in docker-compose.yml (was unpinned `image: postgres`,
      which had silently resolved to 18 and broke against the old-style
      `/var/lib/postgresql/data` mount — switched the mount to
      `/var/lib/postgresql` per the 18+ convention). Validated with a fresh
      container + migrations + the app hitting it.
- [x] Bumped all Go module dependencies (`go get -u ./... && go mod tidy`), including
      the `ariga.io/atlas`/`atlas-go-sdk` major version jump used directly in
      `database/migration.go`, and `go.mod`'s `go` directive (1.22 → 1.26). Verified
      it still builds, vets clean, and round-trips real queries against Postgres 18.
- [x] Frontend: `npm update` brought everything to the newest version allowed by the
      existing `package.json` ranges (nothing left to bump without changing the
      ranges themselves — see below).
- **Frontend is parked for now** (per the user, 2026-09-13) — it's known to need a
  lot of work and isn't the current focus, so the two items below are recorded but
  not being worked on. Backend-only until revisited:
  - Angular is 4 majors behind (18 → 22, as of 2026-09). Bumping version ranges
    directly instead of via `ng update`'s migration schematics risks silent
    breakage across that many majors, and there's no automated frontend test
    coverage to catch regressions — only manual QA in the browser. When picked
    back up: `ng update` one major at a time (18→19→20→21→22), rebuilding and
    manually smoke-testing after each hop.
  - Pre-existing frontend build break, unrelated to any dependency version
    (confirmed by diff — not caused by the dependency bump): `src/app/app.routes.ts`
    imports `./pages/admin/channel/channel.component`, which doesn't exist
    anywhere in `src/app/pages` (only a `live` page exists). `npm run build` fails
    on this regardless of dependency versions. Needs a decision when revisited:
    recreate the missing admin/channel page, or remove the dead route.

## QA deployment (Debian 13, cabrito.ca.devknows.com)

Backend-only deploy (frontend still parked) via git-push-to-deploy:

- `git remote add qa cabrito-qa:cabrito.git` (SSH alias `cabrito-qa` → `cabrito@cabrito.ca.devknows.com`,
  dedicated deploy key `~/.ssh/cabrito_deploy_ed25519` on the dev Mac, configured in `~/.ssh/config`).
- `git push qa main` → bare repo's `post-receive` hook (`/home/cabrito/cabrito.git/hooks/post-receive`)
  checks out `main` into `/home/cabrito/cabrito-app`, stubs `backend/webapp/browser/index.html` (frontend
  parked, needed only so `go:embed` compiles), builds to `/home/cabrito/cabrito-bin/cabrito-server.new`,
  then renames it into place.
- `cabrito.path` (systemd) watches that binary path and restarts `cabrito.service` automatically on
  every deploy — the unprivileged `cabrito` OS account never needs permission to restart a system unit
  itself. Both units run as `User=cabrito`, installed at `/etc/systemd/system/`.
- The `cabrito` account has no `sudo` at all. Go 1.27.1 and the Atlas CLI are installed in user space
  (`~/go-toolchain/bin`, on PATH via `.profile`/`.bashrc`) — no root needed for those. `git`, the Postgres
  role/database, and the systemd units needed root, done once by the user directly.
- Postgres 17 (already running natively on that box, not something we manage) has a `cabrito` role/database
  created for the app; credentials live only in `backend/config.json` on that box.
- **`backend/config.json` is no longer git-tracked** (was committed with the local dev DB URL — fixed as
  part of this work: untracked, added to `.gitignore`, replaced with `backend/config.json.example` as a
  template). Each environment keeps its own real `config.json`, untouched by `checkout -f` since it's
  untracked. **Important:** this untracking fix itself is sitting uncommitted as of this writing — until
  it's committed and pushed to `qa`, a `git push qa main` will re-check-out the old tracked `config.json`
  (dev DB URL) over the QA box's real one. Commit that fix before the next QA deploy.
- Verified end-to-end: service active, 13 migrations applied automatically on boot (via the existing
  `database.RunMigration()`/Atlas SDK path — Atlas CLI now present on that box), API responding both
  locally and externally on port 8080.

## Phase 2 — Generic playlist ingestion

- [x] `POST /api/live/stream/import` — fetches an external M3U/M3U8 playlist
      (`{providerId, playlistUrl, headers?}`) and upserts its channels as
      `LiveStreamSource` rows, alongside the existing `aranha`-scraped ones.
      - Parser (`backend/api/live-stream/m3u_parser.go`) supports `tvg-id`/
        `tvg-name`/`tvg-logo`/`group-title`, `#EXTVLCOPT` auth-header lines, and
        the `URL|Key=Val&...` header-suffix convention several IPTV playlist
        generators use.
      - If an entry's `tvg-id` matches an existing catalog `channel_id`, the
        source is linked to it — this is what actually gets you multi-source
        failover on a channel (Phase 3 builds the health/redundancy logic on
        top of this). Existing catalog channel metadata is never overwritten.
      - Otherwise a minimal channel is auto-created, namespaced
        `{providerId}.{slug}` so it can't collide with the iptv-org catalog or
        another provider's import, using the M3U's own `tvg-logo` (new
        `live_stream_channel.logo_url` column, migration
        `20260913010000_channel_logo_url.sql`) since there's no local cached
        logo for these. `playlist.go`/`xmltv.go` prefer this over the cached
        iptv-org PNG.
      - Re-importing the same `providerId` is idempotent (source id is a hash
        of providerId+URL) and removes sources that disappeared from the
        playlist since the last import (orphaned auto-created channel catalog
        rows are left in place, harmlessly, rather than garbage-collected).
      - **Known gap:** `group-title` is parsed but not persisted — imported
        channels don't get category tags, so they show as "Uncategorized" in
        the M3U output. Fine for now; revisit if it matters in practice.
      - Validated end-to-end (real Postgres 18, real HTTP fetch of a test
        playlist covering all three cases above, plus stale-removal on
        re-import, plus request-validation and unreachable-URL error paths).

## Phase 3 — Multi-source failover

- [ ] Source health tracking: record failures from `segment.go`/`secondary.go`
      fetches, background probe of flagged sources, clear on recovery.
- [ ] `master.go`: exclude sources flagged down (past a grace threshold) when
      building the master playlist for new sessions.
- [ ] Normalize `BANDWIDTH`/`RESOLUTION` attributes across a channel's redundant
      sources so AVPlayer treats them as failover candidates rather than an ABR
      ladder (per Apple's HLS Authoring Spec redundant-streams guidance).

## Later / not committed

- Real programme-schedule ingestion (actual `<programme>` listings — titles,
  descriptions, air times — e.g. from the `iptv-org/epg` project's per-provider
  guides, mapped to Cabrito's channel IDs and refreshed periodically). Without this
  the XMLTV endpoint only ever describes channels, not what's airing.
- Xtream Codes API emulation (nicer per-channel EPG fetch, catch-up flags) if M3U+XMLTV
  turns out to be limiting in practice.
- Jellyfin/Emby Live TV tuner integration (DVR, multi-user) — a bigger project that
  adds a whole separate service, only worth it if DVR/multi-user matters later.
- Plex integration — lowest priority; requires HDHomeRun-protocol emulation since
  Plex Live TV won't accept a raw M3U tuner.
