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

- [x] PPV live-event start/end → XMLTV `<programme>` (2026-12-05): the ppv
      API's `starts_at`/`ends_at` were only used as the live filter; they're now
      persisted per event too. New nullable `event_start`/`event_end` bigint
      columns on `live_stream_channel` (migration
      `20261205010000_ppv_event_window.sql`) + `SetEventWindow`, called from
      `savePpvSourceRecord` only when the parent event's window is fully known
      (the parent is authoritative — substreams share its channel row; 24/7
      channels have no window and stay NULL). `/api/live/xmltv.xml` now emits a
      `<programme>` (title = event name, start/stop in XMLTV's UTC form) for
      channels carrying a window, so UHF can show when a live event starts and
      ends. Ended events are still pruned by the existing stale cleanup, so the
      guide only ever describes currently-live events. Validated end-to-end
      against the dev DB and the real ppv.st API: the Wake Forest vs Miami
      window (17:00–21:00 UTC) stored and emitted as a programme; 24/7 channels
      correctly get none. Still needs the usual manual pass in UHF on Apple TV.
- [ ] New formiga task `ppv` (2026-11-15, **phased; Phase 1 catalog built +
      resolve/verify validated end-to-end**): the ppv.st "Live Now" ingest, reshaped per
      `tmp/ppv/DESIGN.md`. `GET api.ppv.st/api/streams` (category → events tree, backup host
      `api.ppv.cx`) → keep every `always_live` event and every event whose
      `starts_at <= now <= ends_at` (incl. substreams as alternate qualities/feeds under the
      parent's channel slug). **The m3u8 resolution**: the m3u8 isn't in the API — it lives
      behind each event's embed page (`<embed>/fetch`), decoded by a packed JS+WASM runtime
      to a signed, time-boxed `*.indianservers.st/secure/<token>/<start>/<end>/<tag>/
      index.m3u8` needing `Origin`/`Referer` from the embed host. The token is unforgeable
      and the obfuscation can't be cracked statically (see `tmp/ppv/RECON.md §7`), so the
      path is a **headless-browser helper** (`backend/formiga/ppv-helper/resolve.js`,
      puppeteer-core) exec'd per event when `PPV_HELPER` is set, else log + skip; the pure-Go
      resolver stays as the `ppv-probe` diagnostic. **Validated on the dev Mac (2026-11-15):**
      `ppv-probe nfl-network --browser --verify` resolves the m3u8 (host rotated to
      `bharat.indianservers.st` between runs — nothing hardcodes it) and `checkStream` returns
      `OK=true 1920x1080 ~370ms`.
      - **Phase 1 (catalog, BUILT):** live events grouped into `PPV | <Category>` groups
      (`ppv-<slug>` / `PPV | <Category>`, idempotent create + link via
      `LiveChannelCategories.Save`); the event's channel (name + ppv `poster` logo) linked in;
      ended events dropped each run (`DeleteStaleForProvider` guarded on a non-empty keep set
      — a failed/empty fetch never wipes the provider); 3h refresh (`0 */3 * * *`). New
      `Unlink(channelId,categoryId)` on the category join is the only new DB primitive. Source
      path unchanged (pre-resolve; playable now). Needs the `kind='ppv'` row + `PPV_HELPER` +
      a host that reaches the embed network + Chrome.
      - **Phase 2 (deferred):** 24/7 channels (CNN, Fox News, …) attach to existing channels
      via an editable name map + create-if-absent, as a failover source.
      - **Phase 3 (deferred, architectural):** lazy resolution — store a resolve reference on
      the source; a warm-pool resolver on the formiga service; the proxy `Master` resolves for
      `ProviderId=="ppv"` and caches the result (fixes the time-boxed token going stale
      mid-session, which the proxy's per-request re-fetch exposes).
      - **Deferred within Phase 1:** per-device "pick PPV category" batch-assign (the
      channel↔device join + admin endpoint already exist per-channel), "PPV at top of UHF"
      (no category order column; UHF-app-dependent). Start/end display shipped 2026-12-05
      (see Maintenance above) — the event window rides the channel row into the XMLTV
      `<programme>` output.
      `cabrito-server ppv-probe` subcommand in `main.go`; task registered in `buildRegistry`.
- [x] Channel metadata for the `brightcove` task (2026-11-15): the channel name
      is now the site row's `name` (the Brightcove video title — which carries
      stream-specific suffixes like "CityNews Toronto - 24/7 Livestream" — is
      only a fallback); the embedding page's `og:image` is stored as the
      channel's `logo_url` (CityNews's is the on-air "CityNews 24/7" title
      card); and the row's first `countries`/`cities` value is copied onto the
      channel as `country_id`/`city` — for these single-page tasks those
      columns are channel metadata, not the ingest allowlist the iptv-org
      tasks use. New `cities jsonb` column
      (`migrations/20261115000000_formiga_scrape_site_cities.sql`);
      `UpsertMinimal`/`saveSource` take `logoUrl`/`countryId`/`city` and
      only write them when non-empty, so tasks that don't know them (site
      scraper, playlist import) leave values set by hand in the admin UI in
      place. Validated: task run → channel row `CityNews Toronto` / CA /
      Toronto / logo URL → `tvg-name`/`tvg-logo` in `/api/live/playlist.m3u8`;
      second run idempotent (one channel row, one source row).
- [x] Fixed missing audio in proxied master playlists (2026-11-14): the `master.go`
      output loop only re-emitted `*m3u8.PlaylistItem`s, silently dropping the
      `*m3u8.MediaItem` entries (the `#EXT-X-MEDIA` lines) that go-m3u8 parsed — so
      CityNews (ABR variants are video-only; audio lives in a separate rendition,
      `EXT-X-MEDIA:TYPE=AUDIO,URI="5.m3u8"`) played silently: every variant declared
      `AUDIO="Audio"` but nothing defined the group. The loop now passes media items
      through, tokenizing `.m3u8` rendition URIs so they're proxied like variants
      (non-playlist renditions such as subtitle `.vtt` stay dropped), and suffixes
      each source's group ids — plus the `AUDIO`/`CLOSED-CAPTIONS` attributes on that
      source's variants — with the source id, so a channel with several ABR-master
      sources can't emit two conflicting "Audio" groups. Validated: proxied master →
      proxied audio rendition → real 96 KB audio `.ts` segment, for both the full-
      channel and `?sourceId=`-scoped URLs the admin player uses.
- [x] New formiga task `brightcove` (2026-11-14): resolves the current m3u8 behind a
      page that embeds a Brightcove player, re-derived on every run — page's
      `<video-js>` tag (data-account/data-player/data-video-id) → the account's
      per-player JS build (`players.brightcove.net`, embeds `videoCloud.policyKey`) →
      the playback API (`edge.api.brightcove.com/playback/v1/...`, key in a
      `bcov-policy` header; the `?client_id=` query form is rejected) → `sources[0].src`.
      Re-deriving means CDN path rotation (CityNews's is `.../Regional_Live_6/master.m3u8`)
      doesn't need reconfiguration; the m3u8 itself is open/tokenless, the policy key is
      only for the metadata lookup. One `formiga_scrape_site` row per embedding page,
      `kind = 'brightcove'`, `base_url` = the page (see `backend/.secret/scrape-sites.sql`,
      gitignored). Channel slug comes from the page host's first subdomain label
      (`toronto.citynews.ca` → `citynews.toronto`) so regional players under one
      provider get distinct channels. First row: CityNews Toronto's 24/7 stream.
      Validated end to end locally: task run → channel + source rows →
      `/api/live/playlist.m3u8` → proxied master/variant/segment all served.
- [x] Pin Postgres to `postgres:18` in docker-compose.yml (was unpinned `image: postgres`,
      which had silently resolved to 18 and broke against the old-style
      `/var/lib/postgresql/data` mount — switched the mount to
      `/var/lib/postgresql` per the 18+ convention). Validated with a fresh
      container + migrations + the app hitting it.
- [x] Bumped all Go module dependencies (`go get -u ./... && go mod tidy`), including
      the `ariga.io/atlas`/`atlas-go-sdk` major version jump used directly in
      `database/migration.go`, and `go.mod`'s `go` directive (1.22 → 1.26). Verified
      it still builds, vets clean, and round-trips real queries against Postgres 18.
      (Atlas has since been removed entirely — see below.)
- [x] Removed Atlas (2026-09-23): the backend wouldn't start on machines without the
      Atlas CLI on PATH. `database/migration.go` is now a small built-in runner on pgx
      that applies the same `database/migrations/*.sql` files in filename order, one
      transaction per file, under a Postgres advisory lock, tracking them in
      `public.schema_migrations`. On first boot it imports the versions Atlas already
      recorded in `atlas_schema_revisions`, so existing databases don't re-run anything.
      `atlas.sum` and the `atlas-go-sdk` dependency are gone. Verified on the existing
      local DB (14 imported, 0 applied) and on a fresh DB (14 applied, then 0 on restart).
- [x] Frontend: `npm update` brought everything to the newest version allowed by the
      existing `package.json` ranges (nothing left to bump without changing the
      ranges themselves — see below).
- **Frontend is parked for now** (per the user, 2026-09-13) — it's known to need a
  lot of work and isn't the current focus, so the two items below are recorded but
  not being worked on. Backend-only until revisited. (Update 2026-12-05: the build
  break below is fixed and the frontend builds clean again — the source/health UI
  work shipped on it; the Angular version gap still stands.)
  - Angular is 4 majors behind (18 → 22, as of 2026-09). Bumping version ranges
    directly instead of via `ng update`'s migration schematics risks silent
    breakage across that many majors, and there's no automated frontend test
    coverage to catch regressions — only manual QA in the browser. When picked
    back up: `ng update` one major at a time (18→19→20→21→22), rebuilding and
    manually smoke-testing after each hop.
  - ~~Pre-existing frontend build break~~ **fixed** (confirmed 2026-12-05:
    `npm run build` succeeds; the `app.routes.ts` import of the missing
    `pages/admin/channel/channel.component` no longer exists — the admin
    pages were rebuilt under `src/app/admin/`).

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
- The `cabrito` account has no `sudo` at all. Go 1.27.1 is installed in user space
  (`~/go-toolchain/bin`, on PATH via `.profile`/`.bashrc`) — no root needed for it. (The Atlas CLI was
  also installed there, but the app no longer uses it since 2026-09-23 and it can be removed.) `git`, the Postgres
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
  locally and externally on port 8080. (Migrations now use the built-in runner instead of Atlas; on its
  first boot there it will import the box's existing Atlas revisions rather than re-run them.)
- **Two real bugs found and fixed during the first live redeploy** (both root-caused and fixed
  2026-09-14/15):
  1. The `config.json`-untracking fix (above) landed in a commit deployed *after* the box's first-ever
     checkout — since that first checkout had genuinely tracked `config.json` into the bare repo's index,
     the next `checkout -f` correctly-but-unhelpfully deleted it (checkout removes a file that's gone from
     the target tree, even though from the outside it looks like "just an untracked file that should be
     left alone" — it isn't, once it's ever been checked out tracked). Recreated it manually; no code
     change needed, just something to know if `config.json` (or anything else) ever goes through the same
     tracked→untracked transition again on an already-deployed box.
  2. `cabrito.path`'s `Unit=cabrito.service` triggered a plain `systemctl start`, which is a no-op when
     the service is already running — so a redeploy rebuilt the binary but silently kept the *old process*
     running. Fixed by pointing the path unit at a small oneshot wrapper, `cabrito-restart.service`
     (`ExecStart=systemctl restart cabrito.service`), which actually forces the restart. Both unit files
     updated on the box (root, one more one-time step).
- **Unit rename (2026-12-05):** the box ran two overlapping formiga unit
  families — the repo's original `formiga.*` (ExecStart = bare binary, no
  `PPV_*` env) and a hand-made `cabrito-formiga.*` (ExecStart =
  `run-formiga.sh` with the env). Both watched the same binary path, so every
  deploy restarted both and they fought over ports 9090/9091; when the
  env-less one won, every ppv re-resolve 503'd (`PpvBrowserNotConfigured`)
  and playback fell back to expired stored URLs (403 "invalid playlist").
  The repo units are now named `cabrito-formiga.*` (matching what was
  running), ExecStart points at `cabrito-bin/run-formiga.sh` (installed by
  `install-services.sh`), and the installer disables + removes any leftover
  `formiga.*` family. The old family was removed from the QA box by hand
  first; verified one formiga process holds both ports afterwards.
- First real import validated (see Phase 2 below): 8 channels from `iptv-org/iptv`'s Brazil playlist,
  full proxy chain confirmed working end-to-end (master → variant → a real 2.4MB `.ts` segment fetched
  through the proxy with the correct passed-through `video/MP2T` content type).
- **Confirmed working live in UHF on Apple TV (2026-09-15)** — the actual original goal. Playback
  works; user noted the two known gaps below (both already tracked, not new findings): imported
  channels show as "Uncategorized", and the EPG has no programme info.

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

## Phase 2b — Playback stability fixes (2026-12-06)

A round of real-world playback testing (Pluto/FAST channels, CMAF feeds,
encrypted streams, dead-at-content satellite feeds) surfaced a cluster of
proxy bugs, all fixed here:

- [x] Fixed 414 (URI too long) + broken renditions on Pluto/jmp2 channels
      (2026-12-06), three layered bugs found via the curated ingest:
      1. `getStreamInfUrl` joined variant URIs with `url.JoinPath`, which
         percent-encodes the `?` of Pluto's ~3KB `?jwt=...` query into a
         literal `%3F` path segment — upstreams rejected the giant
         single-segment path with 414. Now `url.ResolveReference` (RFC 3986
         merging, query intact).
      2. `splitStreamUrl` stored top-level stream URLs' base as
         `https://host//` (path.Dir's `/` + the appended separator); relative
         resolution preserved the empty segment (`https://host//audio/...`),
         which jmp2.uk also answers 414. Collapsed at ingest, and defensively
         again at resolution time (existing rows keep working).
      3. Variant/rendition URIs are relative to the URL that SERVED the
         master, not the one requested — jmp2.uk 302s to Pluto's stitcher,
         and its `audio/audio/...` rendition URIs only resolve on the final
         host (404 against jmp2). `Master` now resolves against
         `resp.Request.URL` (post-redirect) when there was a redirect.
      Verified end-to-end on Vevo 80s + CBS News Detroit: master → variant →
      audio rendition → a real 391KB `.ts` segment, all 200, variants
      resolving against `ipv4.pluto.tv`.
      Also silenced the `broken pipe` / `superfluous WriteHeader` log spam
      from `segment.go`: those are players cancelling/abandoning segment
      fetches (seek, rendition switch, close) — normal during playback. The
      handler no longer logs client-gone copy errors and no longer tries to
      write an error response on a dead connection; genuine copy failures
      still log.
      `secondary.go` now records a health failure on any non-2xx variant
      response, not only on a parse error (found via CBS: CBS's direct CBSN
      feeds 404 on every variant while their master still advertises them —
      the tracker never saw it because the 404 body happened to parse-fail
      *and* the failure was recorded, but a 404 that parses cleanly, or any
      non-2xx that isn't a parse error, went unrecorded). Verified: a 404
      variant fetch now marks the source `failing` → `down` after the grace
      period → skipped in the master, while the channel's healthy Pluto
      source keeps serving.
      Hardened `checkStream` against dead-at-content feeds (2026-12-06, found
      via Discovery World): it only verified the master playlist answered 200
      with an `#EXTM3U` prefix, so a feed serving valid-looking playlists over
      188-byte TS null-packet segments (the Astra satellite host, 9 cabrito
      channels) passed verification and played as a black screen forever.
      `checkStream` now follows the playlist chain (master → media variant,
      up to 3 hops) and fetches a bounded prefix of the first media segment,
      rejecting it when the payload is a run of null packets. Inconclusive
      results (variant URL rotated to a 404 between hops, non-TS body, fetch
      error) stay permissive — only a definitively stub-sized TS response
      fails. Unit tested with a controlled stub server (null-packet chain
      rejected, real-payload chain passes) plus URL-resolution and
      null-packet-detection cases.
      Fixed a nil-pointer panic in `secondary.go` (found via BET Cinema):
      Pluto's unencrypted variants carry `#EXT-X-KEY:METHOD=NONE` with no
      URI, and the handler dereferenced `*item.Encryptable.URI`
      unconditionally — crashing the variant request mid-playback. URI-less
      key lines now pass through untouched.
      Fixed the auth-key cache poisoning that stalled encrypted Pluto
      channels (BET Cinema) a few seconds in: `auth.go` cached the
      decryption key under the *source id* alone, but Pluto rotates the key
      URL when the content clip/window changes — so after the first clip the
      proxy served the previous clip's key bytes for the new clip's segments
      and decryption failed. The cache is now keyed per key URL
      (`sourceId|url`), and non-2xx key responses are no longer cached or
      served (an error body used to be handed to the player as key bytes for
      the whole TTL).
      And fixed `fragLoadError (HTTP 404)` on CMAF/fMP4 streams (ABC News
      Live): `secondary.go` proxied `EXT-X-KEY` and segments but dropped
      `EXT-X-MAP` — the fMP4 initialization segment — so the player 404'd on
      the init segment before any media. MapItems are now resolved against
      the playlist's URL and proxied like segments. Verified: init segment
      (754B) + media segment (4MB) both 200 on abc-news-live-10.

## Later / not committed — curated US/CA ingestion + EPG

Explored 2026-12-06 (curated iptv-org playlists for real "cable coverage":
US/CA broadcast affiliates, Pluto FAST catalog, 24/7 news feeds) and prototyped,
but held back pending a hand-picked channel list rather than the firehose. The
prototype work is preserved in git stash / can be rebuilt:

- `formiga_scrape_site.playlist_urls` — exact playlist URLs for the
  iptv-org-streams task (curated single files that don't fit the
  `{base_url}/{country}.m3u` shape), taking precedence over the country loop.
- tvg-id channel matching — curated entries carry iptv-org's tvg-id
  (`00sReplay.us@SD`); matching the tvg-id's country part lets a source link
  to an existing catalog channel instead of forking a prefixed duplicate.
- Auto-created namespaced channels for unmatched entries (vs. leaving them
  unassigned and invisible to playlist.m3u8).
- EPG groundwork: `live_stream_channel.tvg_id` column + set-once `SetTvgId`,
  then emit it as the M3U/XMLTV `tvg-id` and serve a filtered
  `https://epg.kanya.io/us/guide.xml.gz` (its channel ids ARE iptv-org
  tvg-ids; coverage measured: us_pluto 222/289, us_cbsn 14/18, us_local ~0 —
  locals have no free EPG — ca_pluto weak except CBC News Network).

## Phase 3 — Multi-source failover

- [x] Source health tracking (`backend/health/health.go`, new package): a small
      in-memory `Tracker` keyed by `sourceId` — `RecordFailure` starts a failure
      streak (idempotent — repeated failures don't reset the streak's start
      time), `RecordSuccess` clears it, `IsDown` reports true once a streak has
      lasted past `GracePeriod` (2 minutes — a single blip doesn't pull a source
      out of rotation). In-memory and per-process by design: state resets on
      restart, which is fine since a freshly restarted process just re-learns
      health quickly, and this app is single-instance.
      `master.go`, `secondary.go`, and `segment.go` all record failures/successes
      from their existing upstream fetches — no new network calls added on the
      live playback path, just observing what was already happening.
      `LiveStreamApi` runs a background goroutine (30s tick) that re-probes only
      sources currently flagged down (not the whole catalog) and clears them on
      recovery — this is what lets a source come back on its own without
      needing a viewer to stumble into it. Re-probing uses per-source
      exponential backoff (2026-12-05): first failed probe → retry in 1m,
      doubling per consecutive failure, capped at 15m; the schedule resets
      when the source recovers (probe or viewer playback) and stale entries
      are pruned each tick. It never gives up — an IPTV source can come back
      at any time — it just stops hammering long-dead ones every 30s.
      Unit tested (`probeBackoffDelay`/`probeDue`/`pruneProbeState`).
- [x] Fixed `down_since` persist violating `provider_id` not-null (2026-12-05,
      found on QA): `set_health_clock.sql` was an upsert (`insert ... on
      conflict`), so persisting the outage clock for a source id the proxy
      couldn't resolve to a full row failed with a not-null constraint error
      on `provider_id` (logged, clock never written — those sources would
      never age out). It's now update-only: the clock is only meaningful for
      sources that already exist, and the proxy never needs to create rows.
- [x] Auto-blacklist / delete of long-dead sources (2026-12-05): sources
      down 7+ days straight are acted on by a new daily formiga task
      (`source-cleanup`, `0 4 * * *`), using two new pieces:
      - **Persisted outage clock**: `live_stream_source.down_since`
        (migration `20261205030000_source_health_clock.sql`). The proxy
        writes it when a failure streak crosses the grace period and clears
        it on any successful fetch (master/secondary/segment/probe), so the
        7-day rule survives proxy restarts (the tracker itself is
        in-memory). Also `blacklist_reason` (`manual` / `auto-unhealthy`).
      - **Crawler keep sets**: `formiga_source_keep` (migration
        `20261205040000_formiga_source_keep.sql`) — each ingest task
        (site-scraper, brightcove, iptv-org-streams, ppv) upserts the source
        ids it still offers upstream at the end of every successful run; a
        failed run leaves the previous row, so a transient failure never
        looks like "everything is gone".
      - **The rule**: down 7+ days AND absent from every provider's keep set
        → DELETE (the crawler is the authority it's retired; manual
        adds/imports have no keep set and are never deleted). Down 7+ days
        but still offered somewhere → auto-blacklist with reason
        `auto-unhealthy` (row + channel link kept for recovery). Un-blacklisting
        from the UI clears reason + `down_since`, giving a fresh 7-day window.
      Validated end-to-end against the local DB: 8-day-down source in a keep
      set → auto-blacklisted (`auto-unhealthy`); removed from the keep set →
      deleted on the next run; 1-day-down source untouched; manual
      un-blacklist clears reason and clock; failure → `failing` in the health
      API, success clears the tracker (down_since persists only past the
      grace period, by design).
      Unit tested (`backend/health/health_test.go`) using a shrinkable
      `GracePeriod` var instead of sleeping for real minutes.
- [x] `master.go`: checks `IsDown` before attempting a source's fetch at all and
      skips it — keeps a known-dead source out of the master playlist for new
      sessions without wasting a request on it every time.
- [x] Source health visibility + blacklist (2026-12-05): the health tracker's
      state is now exposed and manually controllable from the admin UI.
      - `GET /api/live/stream/health` returns the tracker state of every
        source with a recorded failure streak (`failing` = streak in
        progress, `down` = past the grace period and kept out of new
        playback sessions; sources absent from the map are ok). The admin
        sources page polls it every 30s and shows a Health column
        (ok/failing/down badges) next to the existing scan-status column.
      - Blacklist: new persisted `live_stream_source.blacklisted` column
        (migration `20261205020000_source_blacklisted.sql`). A blacklisted
        source is skipped in `master.go` for new sessions regardless of
        health state, and the skip survives restarts (unlike the in-memory
        tracker). `PUT /api/live/stream/source/{sourceId}/blacklist` with
        `{"blacklisted": bool}` toggles it; the sources page has a
        Blacklist/Un-blacklist button per row and a "Blacklisted only"
        filter. An explicitly requested `?sourceId=` still bypasses both
        the blacklist and the health skip, consistent with the existing
        admin-preview semantics. Blacklist state is read-only through the
        generic source CRUD (only the toggle owns it), and re-imports
        don't touch it.
      - Validated end-to-end against the local DB: migration auto-applied
        on boot; toggle → `blacklisted` filter → master playlist skip
        (log: "Skipping blacklisted source"); forced segment failure →
        `failing` in the health endpoint → success cleared it.
- [x] Redundant-stream bandwidth normalization: sources whose upstream isn't
      itself a master playlist (the common case for a single-rendition feed)
      previously got synthesized into a `PlaylistItem` with `BANDWIDTH=0` — an
      AVPlayer-visible bug, not just a style nit. These now share a fixed
      `redundantStreamBandwidth` (2 Mbps) across every such source for a
      channel, so AVPlayer treats them as interchangeable failover candidates
      per Apple's HLS Authoring Spec, instead of a bogus/degenerate quality
      ladder. Sources whose upstream *is* already a master (has its own real
      bandwidth/codecs/resolution) are left untouched — only the previously-
      broken synthesized case is touched, deliberately not attempting to
      reconcile ABR ladders across different sources.
      Validated end-to-end (real Postgres 18, one real working source + one
      deliberately unreachable source on the same channel, shrunk `GracePeriod`
      for the test run): first request attempts both and fails the bad one
      (pre-existing behavior); confirmed via logs that the *second* request
      skips the bad source pre-flight ("Skipping known-down source") instead of
      re-attempting it; confirmed the good source's synthesized entry shows
      `BANDWIDTH=2000000`.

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
