package formiga

import (
	live_stream "cabrito/api/live-stream"
	formigadb "cabrito/formiga/db"
	"cabrito/types"
	"context"
	"fmt"
	"io"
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
// When that doesn't resolve to an existing channel, the source is still
// saved — with no channel_id — as long as it verifiably plays, for manual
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

	var keepIds []string
	var matched, unmatchedSaved, dead, skipped int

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

		for _, entry := range live_stream.ParseM3U(body) {
			if err := ctx.Err(); err != nil {
				return err
			}

			kept, isMatch, isDead, err := ingestStreamEntry(ctx, deps, site.ProviderId, country, &entry)
			if err != nil {
				logger.Printf("%s: %v", country, err)
			}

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
		}
	}

	removed, err := deps.LiveSources.DeleteStaleUnassignedForProvider(site.ProviderId, keepIds)
	if err != nil {
		logger.Printf("%s: failed to clean up stale unassigned sources: %v", site.Name, err)
	}

	logger.Printf("%s: %d matched, %d saved unmatched (for manual linking), %d dead, %d skipped, %d stale unassigned removed",
		site.Name, matched, unmatchedSaved, dead, skipped, removed)

	return nil
}

// ingestStreamEntry handles one playlist entry. It returns the source id it
// kept (empty if the entry was skipped or dead), whether it matched an
// existing channel, and whether it was dropped specifically for failing
// verification (as opposed to being merely malformed).
func ingestStreamEntry(ctx context.Context, deps TaskDeps, providerId, country string, entry *types.ImportedChannel) (kept string, isMatch bool, isDead bool, err error) {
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

	if !exists {
		// No channel to back this one up, so only keep it if it actually
		// plays right now.
		if !verifyStream(ctx, entry.StreamUrl, entry.Headers) {
			return "", false, true, nil
		}
		channelId = ""
	}

	sourceId := hashSourceId(providerId, entry.StreamUrl)

	source, err := buildStreamSource(sourceId, channelId, providerId, name, entry)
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

func buildStreamSource(sourceId, channelId, providerId, name string, entry *types.ImportedChannel) (types.LiveStreamSource, error) {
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
	}, nil
}

// verifyStream confirms an unmatched entry's URL is actually a live,
// fetchable HLS playlist before it's saved with no channel. This is a much
// lighter check than the html scraper's retrying verifier: these are
// one-shot checks against thousands of arbitrary public hosts, not a
// handful of known, retry-worthy targets.
func verifyStream(ctx context.Context, streamUrl string, headers http.Header) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamUrl, nil)
	if err != nil {
		return false
	}
	if len(headers) > 0 {
		req.Header = headers
	} else {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	}

	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}

	prefix := make([]byte, 7)
	n, _ := io.ReadFull(resp.Body, prefix)
	return string(prefix[:n]) == "#EXTM3U"
}
