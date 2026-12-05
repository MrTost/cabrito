package formiga

import (
	live_stream "cabrito/api/live-stream"
	formigadb "cabrito/formiga/db"
	"cabrito/types"
	"context"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// runIptvOrgStreamsIngest pulls per-country M3U playlists from
// iptv-org/iptv's streams/ folder (one file per country, e.g. us.m3u) and
// upserts their entries into live_stream_source. Which countries to pull is
// entirely DB-driven (cabrito.formiga_scrape_site, kind = iptv-org-streams,
// countries) — this file only knows how to parse and match that shape.
//
// Channel matching is best-effort: iptv-org's own tvg-id convention (e.g.
// "48Hours.us") doesn't match the id scheme the iptv-org-database task
// generates (e.g. "Us48Hours"), so entries are matched by recomputing that
// same normalized id from the file's country and a cleaned-up display name.
// Every entry — matched or not — is only saved if it verifiably plays right
// now; public stream lists have a real dead-link rate, and there's no
// existing channel record to have already vetted a matched one either. An
// unmatched-but-working entry is saved with no channel_id, for manual
// linking later (see the Sources page's "Without a channel only" filter).
// Once a source has a channel_id, later runs never change it.
func runIptvOrgStreamsIngest(ctx context.Context, logger *log.Logger, deps TaskDeps) error {
	sites, err := deps.ScrapeSites.ListEnabledScrapeSites(iptvOrgStreamsTaskId)
	if err != nil {
		return fmt.Errorf("loading ingest sources: %w", err)
	}
	if len(sites) == 0 {
		logger.Println("no iptv-org streams sources configured, nothing to do")
		return nil
	}

	client := &http.Client{Timeout: 30 * time.Second}

	for i := range sites {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := ingestIptvOrgStreamsSite(ctx, client, deps, &sites[i], logger); err != nil {
			logger.Printf("%s: %v", sites[i].Name, err)
		}
	}

	return nil
}

func ingestIptvOrgStreamsSite(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, logger *log.Logger) error {
	if len(site.Countries) == 0 {
		return fmt.Errorf("no countries configured — this task fetches one file per configured country, so there's nothing to do without any")
	}

	base := strings.TrimRight(site.BaseUrl, "/")
	// A short, separate timeout for per-stream verify checks: the outer
	// client's 30s is sized for fetching the (small) playlist files, not
	// for thousands of one-off checks against arbitrary public hosts.
	verifyClient := &http.Client{Timeout: 6 * time.Second}

	var keepIds []string
	var processed, matched, unmatchedSaved, dead, skipped int
	progress := newProgressTicker()

	for _, country := range site.Countries {
		if err := ctx.Err(); err != nil {
			return err
		}

		fileUrl := fmt.Sprintf("%s/%s.m3u", base, strings.ToLower(country))
		body, err := fetchBytes(ctx, client, fileUrl, site.UserAgent)
		if err != nil {
			logger.Printf("%s: %v", country, err)
			continue
		}

		entries := live_stream.ParseM3U(body)
		logger.Printf("%s: %s: verifying %d entries", site.Name, country, len(entries))

		countryProcessed := 0
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}

			kept, isMatch, isDead, err := ingestStreamEntry(ctx, deps, site.ProviderId, country, &entry, verifyClient)
			if err != nil {
				logger.Printf("%s: %v", country, err)
			}

			processed++
			countryProcessed++
			switch {
			case kept != "":
				keepIds = append(keepIds, kept)
				if isMatch {
					matched++
				} else {
					unmatchedSaved++
				}
			case isDead:
				dead++
			default:
				skipped++
			}

			progress.tick(logger, func() string {
				return fmt.Sprintf("%s: %s: processed %d/%d entries (%d total this run — %d matched, %d unmatched, %d dead, %d skipped)",
					site.Name, country, countryProcessed, len(entries), processed, matched, unmatchedSaved, dead, skipped)
			})
		}
	}

	removed, err := deps.LiveSources.DeleteStaleUnassignedForProvider(site.ProviderId, keepIds)
	if err != nil {
		logger.Printf("%s: failed to clean up stale unassigned sources: %v", site.Name, err)
	}

	// Record what this run still offers upstream, for the source-cleanup
	// task's "gone from upstream" deletion rule. keepIds holds every entry
	// that verified and was saved this run; an entry upstream dropped entirely
	// is absent from it, which is exactly the deletion signal the cleanup task
	// reads. (An entry that's still listed but fails verification today isn't
	// in keepIds either — but it also isn't deleted by the per-run stale
	// cleanup, and the source-cleanup task only deletes what's been down 7+
	// days, so a one-run verify blip can't destroy a source.)
	if err := deps.SourceKeeps.UpsertSourceKeep(site.ProviderId, keepIds); err != nil {
		logger.Printf("%s: failed to record keep set: %v", site.Name, err)
	}

	logger.Printf("%s: %d matched, %d saved unmatched (for manual linking), %d dead, %d skipped, %d stale unassigned removed",
		site.Name, matched, unmatchedSaved, dead, skipped, removed)

	return nil
}

// ingestStreamEntry handles one playlist entry. It returns the source id it
// kept (empty if the entry was skipped or dead), whether it matched an
// existing channel, and whether it was dropped specifically for failing
// verification (as opposed to being merely malformed).
func ingestStreamEntry(ctx context.Context, deps TaskDeps, providerId, country string, entry *types.ImportedChannel, verifyClient *http.Client) (kept string, isMatch bool, isDead bool, err error) {
	if entry.StreamUrl == "" {
		return "", false, false, nil
	}

	name := cleanStreamName(entry.DisplayName)
	if name == "" {
		return "", false, false, nil
	}

	channelId := normalizeChannelId(country, name)

	exists, err := deps.LiveChannels.Exists(channelId)
	if err != nil {
		return "", false, false, fmt.Errorf("%s: checking channel %s: %w", name, channelId, err)
	}

	// Save it only if it actually plays right now — public stream lists have
	// a real dead-link rate, and a matched entry hasn't been vetted by
	// anything else either, so it gets the same check as an unmatched one.
	check := checkStream(ctx, verifyClient, entry.StreamUrl, func(req *http.Request) {
		applyStreamEntryHeaders(req, entry.Headers)
	})
	if !check.OK {
		return "", false, true, nil
	}

	if !exists {
		channelId = ""
	}

	sourceId := hashSourceId(providerId, entry.StreamUrl)

	source, err := buildStreamSource(sourceId, channelId, providerId, name, entry, check)
	if err != nil {
		return "", false, false, fmt.Errorf("%s: %w", name, err)
	}

	if err := deps.LiveSources.ImportUpsertPreserveChannel(&source); err != nil {
		return "", false, false, fmt.Errorf("%s: failed to save: %w", name, err)
	}

	return sourceId, exists, false, nil
}

// trailingAnnotation strips repeated trailing "(...)"/"[...]" groups from a
// stream's display name — resolution, status flags, etc. — so it's closer
// to the plain channel name the rest of the catalog uses.
var trailingAnnotation = regexp.MustCompile(`\s*[(\[][^()\[\]]*[)\]]\s*$`)

func cleanStreamName(name string) string {
	for {
		trimmed := trailingAnnotation.ReplaceAllString(name, "")
		if trimmed == name {
			break
		}
		name = trimmed
	}

	return strings.TrimSpace(name)
}

func buildStreamSource(sourceId, channelId, providerId, name string, entry *types.ImportedChannel, check StreamCheck) (types.LiveStreamSource, error) {
	sourceUrl, sourceFile, query, err := splitStreamUrl(entry.StreamUrl)
	if err != nil {
		return types.LiveStreamSource{}, fmt.Errorf("parsing stream url: %w", err)
	}

	headers := entry.Headers
	if headers == nil {
		headers = http.Header{}
	}

	return types.LiveStreamSource{
		SourceId:      sourceId,
		ChannelId:     channelId,
		ProviderId:    providerId,
		ChannelName:   name,
		ChannelUrl:    entry.StreamUrl,
		SourceUrl:     sourceUrl,
		SourceFile:    sourceFile,
		SourceHeaders: headers,
		SourceQuery:   query,
		Resolution:    check.Resolution,
		LatencyMs:     check.LatencyMs,
	}, nil
}

// applyStreamEntryHeaders sets whatever headers the M3U entry itself
// specified (via #EXTVLCOPT or the "url|headers" convention); when it
// specified none, it falls back to defaults some streaming servers require
// to not reject a bare request outright. These are one-off public URLs with
// no known referring page, so a self-referencing Referer is the least wrong
// guess available, not a third party's.
func applyStreamEntryHeaders(req *http.Request, headers http.Header) {
	if len(headers) > 0 {
		req.Header = headers.Clone()
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	}
	if req.Header.Get("Referer") == "" {
		req.Header.Set("Referer", req.URL.Scheme+"://"+req.URL.Host+"/")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "*/*")
	}
}
