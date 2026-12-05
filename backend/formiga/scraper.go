package formiga

import (
	formigadb "cabrito/formiga/db"
	"cabrito/types"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// runSiteScraper crawls every enabled row in cabrito.formiga_scrape_site for
// working .m3u8 stream URLs and upserts them into live_stream_source. Which
// sites to crawl, and how to reach them, is entirely DB-driven (see
// formiga/db.ScrapeSite and backend/.secret/scrape-sites.sql, gitignored) —
// this file only knows how to parse the markup once it has a site row.
func runSiteScraper(ctx context.Context, logger *log.Logger, deps TaskDeps) error {
	sites, err := deps.ScrapeSites.ListEnabledScrapeSites(siteScraperTaskId)
	if err != nil {
		return fmt.Errorf("loading scrape sites: %w", err)
	}
	if len(sites) == 0 {
		logger.Println("no scrape sites configured, nothing to do")
		return nil
	}

	client := &http.Client{Timeout: 20 * time.Second}

	var totalUpdated, totalSkipped int

	for i := range sites {
		if err := ctx.Err(); err != nil {
			return err
		}

		site := &sites[i]
		referer := strings.TrimRight(site.BaseUrl, "/") + "/"

		links, err := discoverChannelLinks(ctx, client, site, referer, logger)
		if err != nil {
			logger.Printf("%s: %v", site.Name, err)
			continue
		}
		logger.Printf("%s: found %d candidate channel pages across %d categories", site.Name, len(links), len(site.CategoryPaths))

		updated, skipped, keepIds := scrapeChannelLinks(ctx, client, deps, site, referer, links, logger)
		logger.Printf("%s: %d updated, %d skipped", site.Name, updated, skipped)

		// Record what this run still offers upstream, for the source-cleanup
		// task's "gone from upstream" deletion rule. Only recorded when the
		// crawl completed — a site that errored out mid-run keeps its previous
		// row rather than looking like everything vanished.
		if keepIds != nil {
			if err := deps.SourceKeeps.UpsertSourceKeep(site.ProviderId, keepIds); err != nil {
				logger.Printf("%s: failed to record keep set: %v", site.Name, err)
			}
		}

		totalUpdated += updated
		totalSkipped += skipped
	}

	logger.Printf("done: %d updated, %d skipped across %d sites", totalUpdated, totalSkipped, len(sites))
	return nil
}

// channelLinkPattern finds a channel page's URL and display title on one of
// a site's category listing pages, e.g.:
//
//	<a href="https://example.com/news/some-channel.html" rel="bookmark" title="Some Channel">
//
// linkPrefix scopes the match to a single category, so cross-posted articles
// from other categories in "popular" widgets aren't picked up.
func channelLinkPattern(linkPrefix string) *regexp.Regexp {
	return regexp.MustCompile(`href="(` + regexp.QuoteMeta(linkPrefix) + `[a-z0-9-]+\.html)"[^>]*?title="([^"]+)"`)
}

// m3u8Pattern extracts a quoted .m3u8 URL (with its query string, if any)
// from a channel page. Sites embed it a few different ways (a bare jwplayer
// "file" property, a "var url = ..." assignment for hls.js, a "streamUrl"
// field inside a larger JS config object) and don't always name the file
// "index.m3u8" (some use "playlist.m3u8" on a different CDN) — but in every
// case it's just a JS string literal ending in .m3u8, so one pattern over
// the whole page covers all of them. JS string literals in the page escape
// slashes as \/ and, in some inline JSON, "&" as \u0026; callers must
// unescape both first.
var m3u8Pattern = regexp.MustCompile(`https://[^\s"'\\]*?\.m3u8(?:\?[^\s"'\\]*)?`)

type channelLink struct {
	url  string
	name string
}

// discoverChannelLinks crawls every configured category page and returns the
// deduplicated set of channel pages linked from them.
func discoverChannelLinks(ctx context.Context, client *http.Client, site *formigadb.ScrapeSite, referer string, logger *log.Logger) (map[string]channelLink, error) {
	links := map[string]channelLink{}

	for _, categoryPath := range site.CategoryPaths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		pageUrl := strings.TrimRight(site.BaseUrl, "/") + categoryPath
		body, err := fetchText(ctx, client, pageUrl, site.UserAgent, referer)
		if err != nil {
			logger.Printf("%s: category %s: %v", site.Name, categoryPath, err)
			continue
		}

		linkPrefix := strings.TrimRight(site.BaseUrl, "/") + categoryPath + "/"
		for _, match := range channelLinkPattern(linkPrefix).FindAllStringSubmatch(body, -1) {
			links[match[1]] = channelLink{url: match[1], name: html.UnescapeString(match[2])}
		}
	}

	return links, nil
}

// scrapeChannelLinks visits each candidate channel page, extracts a working
// .m3u8 URL if the page has one, and upserts it into live_stream_source.
func scrapeChannelLinks(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, referer string, links map[string]channelLink, logger *log.Logger) (updated, skipped int, keepIds []string) {
	pageUrls := make([]string, 0, len(links))
	for u := range links {
		pageUrls = append(pageUrls, u)
	}
	sort.Strings(pageUrls)

	var noEmbed, fetchFailed, verifyFailed, saveFailed int
	keepIds = make([]string, 0, len(pageUrls))
	progress := newProgressTicker()

	for i, pageUrl := range pageUrls {
		if ctx.Err() != nil {
			return updated, skipped, nil
		}

		link := links[pageUrl]

		progress.tick(logger, func() string {
			return fmt.Sprintf("%s: checked %d/%d pages so far (%d updated, %d skipped)", site.Name, i, len(pageUrls), updated, skipped)
		})

		body, err := fetchText(ctx, client, pageUrl, site.UserAgent, referer)
		if err != nil {
			logger.Printf("%s: %v", link.name, err)
			fetchFailed++
			skipped++
			continue
		}

		streamUrl := extractM3U8(body)
		if streamUrl == "" {
			// Some pages (plain news articles, or embeds this pattern
			// doesn't recognize) have no .m3u8 URL at all; that's expected,
			// not an error, so it's only counted, not logged per page.
			noEmbed++
			skipped++
			continue
		}

		check := checkStream(ctx, client, streamUrl, func(req *http.Request) {
			applyScraperHeaders(req, site.UserAgent, referer)
		})
		if !check.OK {
			logger.Printf("%s: playlist did not verify, skipping", link.name)
			verifyFailed++
			skipped++
			continue
		}

		slug := strings.TrimSuffix(path.Base(pageUrl), ".html")
		if err := saveSource(deps, site.ProviderId, slug, pageUrl, link.name, streamUrl, site.UserAgent, referer, "", "", "", check); err != nil {
			logger.Printf("%s: failed to save: %v", link.name, err)
			saveFailed++
			skipped++
			continue
		}

		logger.Printf("%s: updated (%s)", link.name, streamUrl)
		updated++
		keepIds = append(keepIds, hashSourceId(site.ProviderId, pageUrl))
	}

	logger.Printf("skip reasons: %d no .m3u8 found, %d failed to verify, %d fetch errors, %d save errors",
		noEmbed, verifyFailed, fetchFailed, saveFailed)

	return updated, skipped, keepIds
}

// unescapeJSString undoes the JS/JSON string escapes seen in stream URLs:
// \/ for slashes (from a "var url = ..." assignment) and \u0026 for & (from
// a JSON-ish config field) — otherwise the regex above would stop matching
// at the backslash and truncate the URL right before its query string.
func unescapeJSString(body string) string {
	body = strings.ReplaceAll(body, `\/`, `/`)
	body = strings.ReplaceAll(body, `\u0026`, `&`)
	return body
}

func extractM3U8(body string) string {
	return m3u8Pattern.FindString(unescapeJSString(body))
}

// logoUrl/countryId/city are channel metadata the task may know about the
// page it scraped (the brightcove task passes the page's og:image and the
// site row's country/city); empty values leave whatever is stored in place.
func saveSource(deps TaskDeps, providerId, slug, pageUrl, name, streamUrl, userAgent, referer, logoUrl, countryId, city string, check StreamCheck) error {
	if slug == "" || slug == "." || slug == "/" {
		return fmt.Errorf("could not derive a slug from %s", pageUrl)
	}
	channelId := providerId + "." + slug

	if err := deps.LiveChannels.UpsertMinimal(channelId, name, logoUrl, countryId, city); err != nil {
		return fmt.Errorf("upserting channel: %w", err)
	}

	parsed, err := url.Parse(streamUrl)
	if err != nil {
		return fmt.Errorf("parsing stream url: %w", err)
	}

	source := types.LiveStreamSource{
		SourceId:    hashSourceId(providerId, pageUrl),
		ChannelId:   channelId,
		ProviderId:  providerId,
		ChannelName: name,
		ChannelUrl:  pageUrl,
		SourceUrl:   parsed.Scheme + "://" + parsed.Host + path.Dir(parsed.Path) + "/",
		SourceFile:  path.Base(parsed.Path),
		SourceHeaders: http.Header{
			"User-Agent": {userAgent},
			"Referer":    {referer},
			"Host":       {parsed.Host},
		},
		SourceQuery: parsed.Query(),
		Resolution:  check.Resolution,
		LatencyMs:   check.LatencyMs,
	}

	return deps.LiveSources.ImportUpsert(&source)
}

// fetchText performs a GET with exactly the User-Agent, Referer and Host
// headers, and returns the response body as text.
func fetchText(ctx context.Context, client *http.Client, target, userAgent, referer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	applyScraperHeaders(req, userAgent, referer)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	return string(body), nil
}

// applyScraperHeaders sets exactly the three headers a scrape target needs
// and nothing else: User-Agent, Referer and Host.
func applyScraperHeaders(req *http.Request, userAgent, referer string) {
	req.Header = http.Header{
		"User-Agent": {userAgent},
		"Referer":    {referer},
		"Host":       {req.URL.Host},
	}
	req.Host = req.URL.Host
}

func hashSourceId(providerId, pageUrl string) string {
	sum := md5.Sum([]byte(providerId + "|" + pageUrl))
	return hex.EncodeToString(sum[:])
}
