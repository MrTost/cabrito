package formiga

// ppv.go
//
// runPpvIngest is the ppv.st "Live Now" ingestion task. The live-now list and
// per-event metadata come from a plain, unauthenticated JSON API
// (api.ppv.st/api/streams) — see tmp/ppv/RECON.md. What's non-trivial is that
// the m3u8 is not in that API: each live event only carries an "iframe" URL to
// an embed page whose packed JS+WASM runtime POSTs to <embed-host>/fetch, decodes
// an obfuscated reply, and fetches a signed, time-boxed indianservers.st
// playlist. The token is unforgeable, so rather than reverse the obfuscator we
// drive a real browser: ppv_browser.go execs ppv-helper/resolve.js, which loads
// the embed and intercepts the *.indianservers.st/**/index.m3u8 request the page
// makes (URL + the exact headers it sent). Everything else here — fetching the
// list, filtering to live, verifying, saving — is done and testable.
//
// One formiga_scrape_site row (kind = ppv, base_url = the api.ppv.st root,
// provider_id = ppv) drives the task; it is applied by hand from
// backend/.secret/scrape-sites.sql, like the other tasks. The browser helper is
// enabled per host with the PPV_HELPER env var (see ppv_browser.go).

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	formigadb "cabrito/formiga/db"
	"cabrito/types"
)

// ppvTaskId is the formiga task id and the kind discriminator on
// formiga_scrape_site rows the ppv task owns.
const ppvTaskId = "ppv"

// ppv247CategoryId / ppv247CategoryName are the catch-all group for a 24/7 ppv
// channel (CNN, Fox News, …) that has no matching existing channel: it becomes
// its own channel under "PPV | 24/7" instead of being dropped.
const (
	ppv247CategoryId   = "ppv-247"
	ppv247CategoryName = "PPV | 24/7"
)

// ppvUserAgent is the browser UA the api.ppv.st and embed hosts expect. It
// matches the captured HAR; a non-browser UA gets 403'd.
const ppvUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"

// ppvAPIResponse is the top of api.ppv.st/api/streams: a list of categories,
// each holding its streams. The live-now items are the nested events.
type ppvAPIResponse struct {
	Success bool          `json:"success"`
	Streams []ppvCategory `json:"streams"`
}

type ppvCategory struct {
	Category string     `json:"category"`
	Streams  []ppvEvent `json:"streams"`
}

// ppvEvent is one live item (and, via Substreams, its quality/alt-feed
// variants — e.g. the 1080p main plus a _540p and a /skycast). AlwaysLive is
// sometimes a bool (top-level) and sometimes an int 0/1 (nested), so it's read
// raw and coerced.
type ppvEvent struct {
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	Tag        string     `json:"tag"`
	SourceTag  string     `json:"source_tag"`
	Poster     string     `json:"poster"`
	URIName    string     `json:"uri_name"`
	StartsAt   int64      `json:"starts_at"`
	EndsAt     int64      `json:"ends_at"`
	AlwaysLive any        `json:"always_live"`
	Iframe     string     `json:"iframe"`
	Substreams []ppvEvent `json:"substreams"`
	Viewers    any        `json:"viewers"`
}

// isAlwaysLive coerces the polymorphic always_live field (bool or 0/1 int).
func (e ppvEvent) isAlwaysLive() bool {
	switch v := e.AlwaysLive.(type) {
	case bool:
		return v
	case float64: // json.Unmarshal into any yields float64 for numbers
		return v != 0
	case int:
		return v != 0
	}
	return false
}

// isLive is the "Live Now" predicate: a 24/7 channel (always_live) or an event
// whose window contains now.
func (e ppvEvent) isLive(now int64) bool {
	if e.isAlwaysLive() {
		return true
	}
	if e.StartsAt > 0 && e.EndsAt > 0 {
		return e.StartsAt <= now && now <= e.EndsAt
	}
	// A bare channel with no window but a 24/7 flag-less record: treat a
	// starts_at==0 as "always on" so 24/7 channels without the flag aren't
	// dropped.
	if e.StartsAt == 0 {
		return true
	}
	return false
}

// ppvEventWindow normalizes an event's air window: it returns (0, 0) unless
// both ends are set, so a missing or half-known window never overwrites a good
// one with zeros.
func ppvEventWindow(ev ppvEvent) (startsAt, endsAt int64) {
	if ev.StartsAt > 0 && ev.EndsAt > 0 {
		return ev.StartsAt, ev.EndsAt
	}
	return 0, 0
}

// runPpvIngest is the task entry. It fetches the live-now list from each
// enabled kind=ppv scrape_site and ingests the currently-live events. limit<=0
// means "all events"; a positive limit caps how many events are resolved (a
// partial run, so stale cleanup is skipped — see ingestPpvSite). cleanup gates
// the stale-cleanup pass (a full run cleans up; a partial run must not, since its
// keep set is incomplete).
func runPpvIngest(ctx context.Context, logger *log.Logger, deps TaskDeps, limit int, cleanup bool) error {
	sites, err := deps.ScrapeSites.ListEnabledScrapeSites(ppvTaskId)
	if err != nil {
		return fmt.Errorf("loading ppv scrape sites: %w", err)
	}
	if len(sites) == 0 {
		logger.Println("no ppv scrape sites configured, nothing to do")
		return nil
	}

	// The m3u8 resolution needs the headless-browser helper (see ppv_browser.go).
	// Say once, up front, if it's not wired up on this host — otherwise every
	// event logs its own skip below.
	if !isPpvBrowserConfigured() {
		logger.Println("ppv: PPV_HELPER not set — m3u8 resolution skipped for every " +
			"event until the browser helper is configured on this host")
	}

	client := &http.Client{Timeout: 30 * time.Second}

	var totalSaved, totalSkipped int
	for i := range sites {
		if err := ctx.Err(); err != nil {
			return err
		}
		saved, skipped := ingestPpvSite(ctx, client, deps, &sites[i], logger, limit, cleanup)
		logger.Printf("%s: %d saved, %d skipped", sites[i].Name, saved, skipped)
		totalSaved += saved
		totalSkipped += skipped
	}

	logger.Printf("ppv done: %d saved, %d skipped across %d sites", totalSaved, totalSkipped, len(sites))
	return nil
}

func ingestPpvSite(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, logger *log.Logger, limit int, cleanup bool) (saved, skipped int) {
	now := time.Now().Unix()
	cid := generatePpvCID()

	body, err := fetchPpvList(ctx, client, site)
	if err != nil {
		logger.Printf("%s: fetching live-now list: %v", site.Name, err)
		return 0, 0
	}

	var resp ppvAPIResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.Printf("%s: parsing live-now list: %v", site.Name, err)
		return 0, 0
	}

	byCategory := collectLiveEventsByCategory(resp, now)
	totalEvents := 0
	for i := range byCategory {
		totalEvents += len(byCategory[i].Events)
	}
	logger.Printf("%s: %d live items across %d categories", site.Name, totalEvents, len(byCategory))

	// Create (idempotently) the "PPV | Events / <Type>" subcategory for each
	// category that has a live timed event, and remember the id for linking. The
	// id derives from the raw category name (not the rotating embed host), so a
	// category maps to one id across runs. A group whose live items are all
	// 24/7 channels gets no event subcategory: 24/7 channels aren't events —
	// they attach to "PPV | 24/7" or an existing channel (see
	// processPpv247Event).
	categoryIds := map[string]string{}
	for i := range byCategory {
		raw := byCategory[i].Category
		if !groupHasTimedEvent(byCategory[i]) {
			continue
		}
		catId := ppvCategoryId(raw)
		categoryIds[raw] = catId
		if err := deps.LiveCategories.Save(&types.IptvOrgCategory{Id: catId, Name: ppvCategoryName(raw)}); err != nil {
			logger.Printf("%s: creating category %q: %v", site.Name, raw, err)
		}
	}

	// The source ids of every live event + substream this run are the "keep" set
	// for stale cleanup: a ppv source not in it belongs to an event that ended
	// since the last run and is dropped.
	keepSourceIds := collectPpvKeepSourceIds(site.ProviderId, byCategory)

	// A partial run (limit>0) can't compute a complete keep set, so it must not
	// prune — only a full run cleans up. A --no-cleanup full run also skips it.
	shouldCleanup := cleanup && limit <= 0

	// Persist the keep set for the source-cleanup task (the authority on
	// "still offered upstream" vs "gone"). Only a full run's set is complete
	// enough to record; a partial run leaves the previous row in place.
	if shouldCleanup {
		if err := deps.SourceKeeps.UpsertSourceKeep(site.ProviderId, keepSourceIds); err != nil {
			logger.Printf("ppv: failed to record keep set: %v", err)
		}
	}

	// Optional 24/7 name map (PPV_247_MAP): point a ppv 24/7 channel at a
	// specific existing channel when a plain name match is ambiguous (e.g. "CNN"
	// vs "CNN International"). Unset => name-match + create-if-absent only.
	overrides := loadPpv247Overrides(logger)

	progress := newProgressTicker()
	done := 0
loop:
	for i := range byCategory {
		catId := categoryIds[byCategory[i].Category]
		for j := range byCategory[i].Events {
			if err := ctx.Err(); err != nil {
				if shouldCleanup {
					cleanupStalePpvSources(deps, site.ProviderId, keepSourceIds, logger)
				}
				return saved, skipped
			}

			// Stop after `limit` events once we've hit the cap; categories are
			// already created in full above, so a partial run still builds every
			// "PPV | <Category>" group, it just resolves fewer events.
			if limit > 0 && done >= limit {
				break loop
			}

			ev := byCategory[i].Events[j]
			channelSlug := ppvChannelSlug(ev.URIName)
			if ev.isAlwaysLive() {
				// A 24/7 channel (CNN, Fox News, …): attach its source to an
				// existing channel by name instead of cataloguing it as an event
				// — see processPpv247Event.
				if processPpv247Event(ctx, client, deps, site, ev, cid, overrides, logger) {
					saved++
				} else {
					skipped++
				}
			} else if processPpvEvent(ctx, client, deps, site, ev, channelSlug, cid, catId, logger) {
				saved++
			} else {
				skipped++
			}

			done++
			progress.tick(logger, func() string {
				return fmt.Sprintf("%s: processed %d/%d live items (%d saved, %d skipped)", site.Name, done, totalEvents, saved, skipped)
			})
		}
	}

	// Events that ended since the last run are gone from byCategory, so their
	// source ids aren't in keepSourceIds: drop the stale ppv sources. The guard
	// (non-empty keep set) means a failed or empty fetch can never wipe the
	// provider — only a healthy full run prunes.
	if shouldCleanup {
		cleanupStalePpvSources(deps, site.ProviderId, keepSourceIds, logger)
	}

	return saved, skipped
}

// processPpvEvent resolves and saves the main source plus each substream for a
// live event, all under the event's channel, and links that channel into its
// "PPV | <Category>" group. It returns whether the main source was saved (used
// to decide the event counts and the stale-keep list).
func processPpvEvent(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, ev ppvEvent, channelSlug, cid, categoryId string, logger *log.Logger) bool {
	// The parent event's air window is authoritative for the whole channel
	// (substreams share its channel row); a substream's own starts_at/ends_at,
	// when present, describe the same event.
	startsAt, endsAt := ppvEventWindow(ev)

	// The parent's own source first.
	saved := savePpvSource(ctx, client, deps, site, ev, channelSlug, cid, categoryId, startsAt, endsAt, logger)

	// Substreams are alternate qualities/feeds of the same event; each becomes
	// its own source under the same channel (that's what gives the proxy its
	// failover ladder) and shares the parent's category.
	for j := range ev.Substreams {
		if err := ctx.Err(); err != nil {
			return saved
		}
		sub := ev.Substreams[j]
		if sub.URIName == "" {
			continue
		}
		savePpvSource(ctx, client, deps, site, sub, channelSlug, cid, categoryId, startsAt, endsAt, logger)
	}

	return saved
}

// resolvePpvFetch resolves an event's m3u8 via the headless-browser helper and
// verifies it plays now, returning the fetch + verify result on success. On any
// failure (helper not configured, a resolve error, or a stream that didn't
// verify) it logs and returns ok=false so the caller skips the event rather than
// aborting the run. Shared by the timed-event and 24/7 paths.
func resolvePpvFetch(ctx context.Context, client *http.Client, ev ppvEvent, cid string, logger *log.Logger) (fetch *PpvFetch, check StreamCheck, ok bool) {
	if ev.URIName == "" {
		return nil, StreamCheck{}, false
	}

	embedHost := ppvEmbedHost(ev.Iframe)
	// The m3u8 is resolved by driving a real browser (see ppv_browser.go /
	// ppv-helper/resolve.js): the embed's packed runtime produces a signed,
	// time-boxed indianservers.st token we can't forge, so we intercept the
	// request the page makes instead of decoding it ourselves.
	f, err := resolvePpvM3U8Browser(ctx, embedHost, ev.URIName, cid)
	if err != nil {
		if _, notConfigured := err.(PpvBrowserNotConfigured); notConfigured {
			logger.Printf("%s [%s]: ppv browser helper not configured (set PPV_HELPER); skipping", ev.Name, ev.URIName)
		} else {
			logger.Printf("%s [%s]: resolve failed: %v", ev.Name, ev.URIName, err)
		}
		return nil, StreamCheck{}, false
	}

	// Verify the resolved URL actually plays now, with the exact headers the
	// indianservers host requires.
	c := checkStream(ctx, client, f.M3U8, func(req *http.Request) {
		applyPpvSourceHeaders(req, f.Headers)
	})
	if !c.OK {
		logger.Printf("%s [%s]: m3u8 %s did not verify, skipping", ev.Name, ev.URIName, f.M3U8)
		return nil, StreamCheck{}, false
	}

	return f, c, true
}

// savePpvSource resolves one timed event's m3u8 and upserts it under channelSlug,
// then links the channel into categoryId. startsAt/endsAt are the parent event's
// air window (unix seconds; 0 when unknown) stored on the channel for the XMLTV
// guide. On any failure it logs and returns false (the event is skipped, not
// errored — one dead or unresolvable item shouldn't abort the run).
func savePpvSource(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, ev ppvEvent, channelSlug, cid, categoryId string, startsAt, endsAt int64, logger *log.Logger) bool {
	fetch, check, ok := resolvePpvFetch(ctx, client, ev, cid, logger)
	if !ok {
		return false
	}

	pageUrl := ppvCanonicalPage(ev.URIName)
	if err := savePpvSourceRecord(deps, site, ev, channelSlug, pageUrl, fetch.M3U8, fetch.Headers, check, categoryId, startsAt, endsAt); err != nil {
		logger.Printf("%s [%s]: save failed: %v", ev.Name, ev.URIName, err)
		return false
	}

	logger.Printf("%s [%s]: updated (%s, %s)", ev.Name, ev.URIName, fetch.M3U8, orDash(check.Resolution))
	return true
}

// processPpv247Event resolves and saves the main source plus each substream for a
// 24/7 ppv channel, attaching each to its matched-or-created target channel (see
// resolvePpv247Channel). It returns whether the main source was saved.
func processPpv247Event(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, ev ppvEvent, cid string, overrides map[string]string, logger *log.Logger) bool {
	// The parent's own source first.
	saved := savePpvSource247(ctx, client, deps, site, ev, cid, overrides, logger)

	// Substreams are alternate qualities/feeds of the same channel; each joins
	// the same target channel's source ladder.
	for j := range ev.Substreams {
		if err := ctx.Err(); err != nil {
			return saved
		}
		sub := ev.Substreams[j]
		if sub.URIName == "" {
			continue
		}
		savePpvSource247(ctx, client, deps, site, sub, cid, overrides, logger)
	}

	return saved
}

// savePpvSource247 resolves a 24/7 channel's m3u8 and upserts it as a failover
// source under its target channel — an existing channel matched by name (the ppv
// source simply joins that channel's source ladder, ranked by latency), or, when
// nothing matches, a new ppv-owned channel under "PPV | 24/7". The target decision
// is resolvePpv247Channel; an override map (PPV_247_MAP) can point a channel at a
// specific existing one.
func savePpvSource247(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, ev ppvEvent, cid string, overrides map[string]string, logger *log.Logger) bool {
	fetch, check, ok := resolvePpvFetch(ctx, client, ev, cid, logger)
	if !ok {
		return false
	}

	channelId, created, err := resolvePpv247Channel(deps, site.ProviderId, ev, overrides, logger)
	if err != nil {
		logger.Printf("%s [%s]: 24/7 target resolution failed: %v", ev.Name, ev.URIName, err)
		return false
	}

	// A matched existing channel keeps its own name/logo/category; only a freshly
	// created channel gets named and grouped under "PPV | 24/7". It must exist
	// before the source upsert below, since the source's foreign key references
	// it.
	if created {
		if err := deps.LiveCategories.Save(&types.IptvOrgCategory{Id: ppv247CategoryId, Name: ppv247CategoryName}); err != nil {
			logger.Printf("%s [%s]: creating 24/7 category: %v", ev.Name, ev.URIName, err)
		}
		if err := deps.LiveChannels.UpsertMinimal(channelId, ev.Name, ev.Poster, "", ""); err != nil {
			logger.Printf("%s [%s]: upserting channel: %v", ev.Name, ev.URIName, err)
			return false
		}
		if err := deps.LiveChannelCategories.Save(channelId, ppv247CategoryId); err != nil {
			logger.Printf("%s [%s]: linking 24/7 category: %v", ev.Name, ev.URIName, err)
		}
	}

	source := types.LiveStreamSource{
		SourceId:      hashPpvSourceId(site.ProviderId, ev.URIName),
		ChannelId:     channelId,
		ProviderId:    site.ProviderId,
		ChannelName:   ev.Name,
		ChannelUrl:    ppvCanonicalPage(ev.URIName),
		SourceHeaders: fetch.Headers,
		Resolution:    check.Resolution,
		LatencyMs:     check.LatencyMs,
	}
	applyPpvSourceUrl(&source, fetch.M3U8)
	if err := deps.LiveSources.ImportUpsert(&source); err != nil {
		logger.Printf("%s [%s]: save failed: %v", ev.Name, ev.URIName, err)
		return false
	}

	if created {
		logger.Printf("%s [%s]: 24/7 created channel %s under %s (%s)", ev.Name, ev.URIName, channelId, ppv247CategoryName, orDash(check.Resolution))
	} else {
		logger.Printf("%s [%s]: 24/7 attached to existing channel %s (%s)", ev.Name, ev.URIName, channelId, orDash(check.Resolution))
	}
	return true
}

// resolvePpv247Channel decides which channel a 24/7 ppv event attaches to, in
// order: (1) an explicit override from the PPV_247_MAP map, (2) an existing
// channel matched by the event's own name, (3) a new ppv-owned channel under
// "PPV | 24/7". created is true only for case (3).
func resolvePpv247Channel(deps TaskDeps, providerId string, ev ppvEvent, overrides map[string]string, logger *log.Logger) (channelId string, created bool, err error) {
	// 1. An explicit override wins: point this event at a named existing channel.
	if target, ok := overrides[strings.TrimSpace(ev.Name)]; ok && strings.TrimSpace(target) != "" {
		if id, found, e := deps.LiveChannels.FindByName(target); e != nil {
			return "", false, fmt.Errorf("looking up override target %q: %w", target, e)
		} else if found {
			return id, false, nil
		}
		// The override names a channel that doesn't exist yet; fall through to a
		// plain name match / create so the run still produces a source.
		logger.Printf("%s: 24/7 override target %q not found; matching by event name", ev.Name, target)
	}

	// 2. Match an existing channel by the event's own name.
	if id, found, e := deps.LiveChannels.FindByName(strings.TrimSpace(ev.Name)); e != nil {
		return "", false, fmt.Errorf("looking up event name: %w", e)
	} else if found {
		return id, false, nil
	}

	// 3. No match: create a new ppv-owned channel under "PPV | 24/7".
	return providerId + "." + ppvChannelSlug(ev.URIName), true, nil
}

// loadPpv247Overrides reads the optional 24/7 name map from PPV_247_MAP, a JSON
// object of "ppv 24/7 event name" -> "existing channel name". It's an
// edit-in-place way to point a ppv 24/7 channel at a specific existing channel
// when a plain name match is ambiguous (e.g. "CNN" vs "CNN International").
// Unset => no overrides (nil map).
func loadPpv247Overrides(logger *log.Logger) map[string]string {
	path := os.Getenv("PPV_247_MAP")
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Printf("ppv: could not read PPV_247_MAP %q: %v", path, err)
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		logger.Printf("ppv: PPV_247_MAP %q is not a JSON object: %v", path, err)
		return nil
	}
	logger.Printf("ppv: loaded %d 24/7 override(s) from %s", len(m), path)
	return m
}

// savePpvSourceRecord builds and upserts the LiveStreamSource and links its
// channel into the "PPV | <Category>" group (categoryId). It's a ppv variant of
// saveSource (scraper.go) because the ppv m3u8 needs an Origin header the shared
// helper doesn't set, and because it does the category link. startsAt/endsAt are
// the event's air window (unix seconds; 0,0 when unknown) — stored on the channel
// so the XMLTV guide can emit a <programme> with real start/stop times.
func savePpvSourceRecord(deps TaskDeps, site *formigadb.ScrapeSite, ev ppvEvent, channelSlug, pageUrl, m3u8 string, headers http.Header, check StreamCheck, categoryId string, startsAt, endsAt int64) error {
	channelId := site.ProviderId + "." + channelSlug

	if err := deps.LiveChannels.UpsertMinimal(channelId, ev.Name, ev.Poster, "", ""); err != nil {
		return fmt.Errorf("upserting channel: %w", err)
	}

	if startsAt > 0 && endsAt > 0 {
		if err := deps.LiveChannels.SetEventWindow(channelId, startsAt, endsAt); err != nil {
			return fmt.Errorf("setting event window: %w", err)
		}
	}

	source := types.LiveStreamSource{
		SourceId:      hashPpvSourceId(site.ProviderId, ev.URIName),
		ChannelId:     channelId,
		ProviderId:    site.ProviderId,
		ChannelName:   ev.Name,
		ChannelUrl:    pageUrl,
		SourceHeaders: headers,
		Resolution:    check.Resolution,
		LatencyMs:     check.LatencyMs,
	}
	// Split the URL into SourceUrl/SourceFile the way the proxy expects, but
	// keep the full path+query (the token lives in the path, so it must not be
	// stripped).
	applyPpvSourceUrl(&source, m3u8)

	if err := deps.LiveSources.ImportUpsert(&source); err != nil {
		return err
	}

	// Link the channel into its PPV category so the UHF shows it under
	// "PPV | <Category>". Idempotent; a substream re-links the same channel.
	// The link is left in place when the event ends (DeleteStaleForProvider
	// drops the source, which is what hides it from the UHF — a source-less
	// channel isn't listed), so a channel that reappears in a later event is
	// already grouped.
	if categoryId != "" {
		if err := deps.LiveChannelCategories.Save(channelId, categoryId); err != nil {
			return fmt.Errorf("linking category: %w", err)
		}
	}

	return nil
}

// applyPpvSourceUrl splits a resolved m3u8 URL into SourceUrl (origin +
// directory) and SourceFile (the file), leaving the query in SourceQuery. The
// indianservers token is in the path (…/secure/<token>/<tag>/index.m3u8), so
// unlike the generic splitStreamUrl we must not drop path segments.
func applyPpvSourceUrl(source *types.LiveStreamSource, m3u8 string) {
	parsed, err := url.Parse(m3u8)
	if err != nil {
		// Keep the raw URL in SourceFile so a parse hiccup doesn't lose the
		// source; the proxy still gets a usable reference.
		source.SourceUrl = m3u8
		source.SourceFile = "index.m3u8"
		return
	}
	source.SourceUrl = parsed.Scheme + "://" + parsed.Host + path.Dir(parsed.Path) + "/"
	source.SourceFile = path.Base(parsed.Path)
	source.SourceQuery = parsed.Query()
	// Host header mirrors the proxy's own header convention.
	if source.SourceHeaders == nil {
		source.SourceHeaders = http.Header{}
	}
	source.SourceHeaders.Set("Host", parsed.Host)
}

// ppvCanonicalPage is the stable per-event page URL, used as the source_id
// input so a rotating embed host doesn't churn the source identity.
func ppvCanonicalPage(uriName string) string {
	return "https://ppv.st/live/" + uriName
}

// ppvChannelSlug turns an event uri_name into a channel slug. The parent
// uri_name has no quality/alt suffix (substreams carry _540p or /skycast and
// are saved under the parent's slug), so a straight path→dash is enough.
func ppvChannelSlug(uriName string) string {
	slug := strings.NewReplacer("/", "-", " ", "-").Replace(uriName)
	return strings.Trim(slug, "-")
}

// ppvEmbedHost extracts the embed host from an event's iframe URL, falling back
// to the observed default when absent.
func ppvEmbedHost(iframe string) string {
	if iframe == "" {
		return "taifood-blog.asia"
	}
	if strings.Contains(iframe, "://") {
		rest := iframe[strings.Index(iframe, "://")+3:]
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			return rest[:slash]
		}
		return rest
	}
	return "taifood-blog.asia"
}

func applyPpvSourceHeaders(req *http.Request, headers http.Header) {
	req.Header = headers.Clone()
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", ppvUserAgent)
	}
}

func collectLiveEvents(resp ppvAPIResponse, now int64) []ppvEvent {
	var live []ppvEvent
	for _, cat := range resp.Streams {
		for i := range cat.Streams {
			if cat.Streams[i].isLive(now) {
				live = append(live, cat.Streams[i])
			}
		}
	}
	return live
}

// liveEventGroup is one ppv category with its currently-live events, so the
// ingest loop can create the "PPV | <Category>" group and link each event into
// it. (collectLiveEvents, the flat form, is still used by ppv-probe.)
type liveEventGroup struct {
	Category string
	Events   []ppvEvent
}

func collectLiveEventsByCategory(resp ppvAPIResponse, now int64) []liveEventGroup {
	var groups []liveEventGroup
	for i := range resp.Streams {
		cat := resp.Streams[i]
		var events []ppvEvent
		for j := range cat.Streams {
			if cat.Streams[j].isLive(now) {
				events = append(events, cat.Streams[j])
			}
		}
		if len(events) > 0 {
			groups = append(groups, liveEventGroup{Category: cat.Category, Events: events})
		}
	}
	return groups
}

// groupHasTimedEvent reports whether a category group has at least one live
// event that isn't a 24/7 channel. Groups without one get no "PPV | Events /
// <Type>" subcategory — 24/7 channels live under "PPV | 24/7" instead.
func groupHasTimedEvent(group liveEventGroup) bool {
	for j := range group.Events {
		if !group.Events[j].isAlwaysLive() {
			return true
		}
	}
	return false
}

// collectPpvKeepSourceIds is the set of ppv source ids that should survive a
// stale-cleanup pass: every live event's main source plus each substream, keyed
// the same way savePpvSourceRecord writes them. A source id absent from this set
// belongs to an event that ended and is dropped by DeleteStaleForProvider.
func collectPpvKeepSourceIds(providerId string, groups []liveEventGroup) []string {
	keep := map[string]struct{}{}
	add := func(uri string) {
		if uri == "" {
			return
		}
		keep[hashPpvSourceId(providerId, uri)] = struct{}{}
	}
	for i := range groups {
		for j := range groups[i].Events {
			ev := groups[i].Events[j]
			add(ev.URIName)
			for k := range ev.Substreams {
				add(ev.Substreams[k].URIName)
			}
		}
	}
	ids := make([]string, 0, len(keep))
	for id := range keep {
		ids = append(ids, id)
	}
	return ids
}

// cleanupStalePpvSources drops ppv sources for events that ended since the last
// run. It's guarded on a non-empty keep set: a successful fetch of the live list
// is non-empty (the 24/7 channels are always live), so only a healthy run prunes;
// a failed or empty fetch leaves every source in place. Provider-scoped, so it
// never touches another provider's source on a shared channel.
func cleanupStalePpvSources(deps TaskDeps, providerId string, keepSourceIds []string, logger *log.Logger) {
	if len(keepSourceIds) == 0 {
		return
	}
	removed, err := deps.LiveSources.DeleteStaleForProvider(providerId, keepSourceIds)
	if err != nil {
		logger.Printf("ppv cleanup: %v", err)
		return
	}
	if removed > 0 {
		logger.Printf("ppv cleanup: removed %d stale source(s) for ended events", removed)
	}

	// An ended event's channel is now source-less: drop it (and its
	// category/language links) so the admin UI doesn't accumulate rows for
	// events that are no longer live.
	channelsRemoved, err := deps.LiveChannels.DeleteSourcelessByPrefix(providerId)
	if err != nil {
		logger.Printf("ppv cleanup: %v", err)
		return
	}
	if channelsRemoved > 0 {
		logger.Printf("ppv cleanup: removed %d source-less channel(s) for ended events", channelsRemoved)
	}
}

// ppvCategoryName is the display name for a ppv event category. Event types are
// subcategories of the "PPV | Events" group ("PPV | Events / <Type>"), so they
// never collide with the catalog's own categories and read as a hierarchy.
func ppvCategoryName(category string) string {
	return "PPV | Events / " + category
}

// ppvCategoryId is the stable id for a ppv event category. It derives from the
// raw category name (never the rotating embed host), so a category maps to one id
// across runs and to one "PPV | Events / <Type>" group.
func ppvCategoryId(category string) string {
	return "ppv-events-" + ppvSlug(category)
}

// ppvSlug lowercases and collapses any run of non-alphanumerics to a single
// dash, for a stable, id-safe slug of a ppv category name.
func ppvSlug(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case !prevDash:
			b.WriteRune('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func fetchPpvList(ctx context.Context, client *http.Client, site *formigadb.ScrapeSite) ([]byte, error) {
	listURL := fmt.Sprintf("%s/api/streams", strings.TrimRight(site.BaseUrl, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", orDefault(site.UserAgent, ppvUserAgent))
	req.Header.Set("Origin", "https://ppv.st")
	req.Header.Set("Referer", "https://ppv.st/")
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func hashPpvSourceId(providerId, uriName string) string {
	sum := md5.Sum([]byte(providerId + "|ppv|" + uriName))
	return hex.EncodeToString(sum[:])
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func orDash(v string) string {
	if v == "" {
		return "no-res"
	}
	return v
}
