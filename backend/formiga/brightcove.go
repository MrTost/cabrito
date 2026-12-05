package formiga

import (
	formigadb "cabrito/formiga/db"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

// runBrightcoveIngest finds the current m3u8 URL behind pages that embed a
// Brightcove player (one formiga_scrape_site row per page, kind =
// brightcove; base_url is the embedding page). The page never contains the
// stream URL — it only identifies a Brightcove video — so the URL is
// re-derived on every run through a three-step chain, each step needing the
// previous one's result:
//
//  1. The page's <video-js> tag carries data-account / data-player /
//     data-video-id, and the page loads the account's per-player JS build
//     from players.brightcove.net.
//  2. That build embeds the account's API policy key (videoCloud.policyKey).
//  3. Brightcove's playback API accepts the key in a bcov-policy header and
//     returns the video record, whose sources are the current m3u8 URLs.
//
// Re-deriving instead of storing means a stream that rotates its CDN path
// (CityNews's is e.g. ".../Regional_Live_6/master.m3u8") keeps working
// without reconfiguring the site row. For the open streams this targets the
// m3u8 itself carries no token — the policy key is only needed for the
// metadata lookup, never for playback.
func runBrightcoveIngest(ctx context.Context, logger *log.Logger, deps TaskDeps) error {
	sites, err := deps.ScrapeSites.ListEnabledScrapeSites(brightcoveTaskId)
	if err != nil {
		return fmt.Errorf("loading brightcove sites: %w", err)
	}
	if len(sites) == 0 {
		logger.Println("no brightcove sites configured, nothing to do")
		return nil
	}

	client := &http.Client{Timeout: 30 * time.Second}

	for i := range sites {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := ingestBrightcoveSite(ctx, client, deps, &sites[i], logger); err != nil {
			logger.Printf("%s: %v", sites[i].Name, err)
		}
	}

	return nil
}

func ingestBrightcoveSite(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, logger *log.Logger) error {
	pageUrl := strings.TrimRight(site.BaseUrl, "/")
	referer := pageUrl + "/"

	body, err := fetchText(ctx, client, pageUrl, site.UserAgent, referer)
	if err != nil {
		return fmt.Errorf("fetching page: %w", err)
	}

	embed, err := extractBrightcoveEmbed(body, pageUrl)
	if err != nil {
		return err
	}

	policyKey, err := fetchBrightcovePolicyKey(ctx, client, embed.BuildUrl, site.UserAgent, referer)
	if err != nil {
		return err
	}

	video, err := fetchBrightcoveVideo(ctx, client, policyKey, site.UserAgent, referer, embed)
	if err != nil {
		return err
	}

	streamUrl := video.hlsSource()
	if streamUrl == "" {
		return fmt.Errorf("video %q has no HLS source", video.Name)
	}

	check := checkStream(ctx, client, streamUrl, func(req *http.Request) {
		applyScraperHeaders(req, site.UserAgent, referer)
	})
	if !check.OK {
		return fmt.Errorf("playlist did not verify: %s", streamUrl)
	}

	// The site row's name is the channel name ("CityNews Toronto"); the
	// Brightcove video title carries stream-specific suffixes
	// ("CityNews Toronto - 24/7 Livestream") and is only a fallback.
	name := site.Name
	if name == "" {
		name = video.Name
	}

	var countryId, city string
	if len(site.Countries) > 0 {
		countryId = site.Countries[0]
	}
	if len(site.Cities) > 0 {
		city = site.Cities[0]
	}

	if err := saveSource(deps, site.ProviderId, channelSlugForPage(pageUrl), pageUrl, name, streamUrl, site.UserAgent, referer, extractOgImage(body, pageUrl), countryId, city, check); err != nil {
		return fmt.Errorf("failed to save: %w", err)
	}

	// Record the keep set for the source-cleanup task. One brightcove site is
	// one source, so the set is just this page's source id — recorded only on
	// success, so a failed fetch/verify leaves the previous row in place.
	if err := deps.SourceKeeps.UpsertSourceKeep(site.ProviderId, []string{hashSourceId(site.ProviderId, pageUrl)}); err != nil {
		logger.Printf("%s: failed to record keep set: %v", site.Name, err)
	}

	logger.Printf("%s: updated (%s)", name, streamUrl)
	return nil
}

var (
	ogImageMetaPattern = regexp.MustCompile(`(?is)<meta\b[^>]*property=["']og:image["'][^>]*>`)
	metaContentPattern = regexp.MustCompile(`content=["']([^"']+)["']`)
)

// extractOgImage returns the page's og:image as an absolute URL — the
// stream operator's own branding for the page (CityNews's is the on-air
// "CityNews 24/7" title card), which makes for the channel's logo. Pages
// without one return "" so the stored logo is left in place.
func extractOgImage(page, pageUrl string) string {
	tag := ogImageMetaPattern.FindString(page)
	if tag == "" {
		return ""
	}

	match := metaContentPattern.FindStringSubmatch(tag)
	if match == nil {
		return ""
	}

	base, err := url.Parse(pageUrl)
	if err != nil {
		return ""
	}

	ref, err := url.Parse(match[1])
	if err != nil {
		return ""
	}

	return base.ResolveReference(ref).String()
}

// brightcoveEmbed is what a page's Brightcove <video-js> tag identifies.
type brightcoveEmbed struct {
	Account  string
	Player   string
	VideoId  string
	BuildUrl string // per-player JS build that carries the account's policy key
}

var (
	videoJsTagPattern  = regexp.MustCompile(`(?s)<video-js\b[^>]*>`)
	dataAttrPattern    = regexp.MustCompile(`data-(video-id|account|player)="([^"]+)"`)
	buildScriptPattern = regexp.MustCompile(`https://players\.brightcove\.net/\d+/\S+?/index\.min\.js`)
	policyKeyPattern   = regexp.MustCompile(`policyKey\s*:\s*"([^"]+)"`)
)

// extractBrightcoveEmbed reads the page's first <video-js> tag. A page can
// embed several Brightcove players, but the one to keep is the first (the
// rows that use this task point at pages where the live player leads).
func extractBrightcoveEmbed(page, pageUrl string) (brightcoveEmbed, error) {
	tag := videoJsTagPattern.FindString(page)
	if tag == "" {
		return brightcoveEmbed{}, fmt.Errorf("no <video-js> embed found on %s", pageUrl)
	}

	var embed brightcoveEmbed
	for _, m := range dataAttrPattern.FindAllStringSubmatch(tag, -1) {
		switch m[1] {
		case "account":
			embed.Account = m[2]
		case "player":
			embed.Player = m[2]
		case "video-id":
			embed.VideoId = m[2]
		}
	}
	if embed.Account == "" || embed.Player == "" || embed.VideoId == "" {
		return brightcoveEmbed{}, fmt.Errorf(
			"incomplete <video-js> embed on %s (account=%q player=%q video-id=%q)",
			pageUrl, embed.Account, embed.Player, embed.VideoId)
	}

	// The page loads the per-player build from a script tag; fall back to
	// its fixed URL shape (default embed) if that tag is ever missing.
	if build := buildScriptPattern.FindString(page); build != "" {
		embed.BuildUrl = build
	} else {
		embed.BuildUrl = fmt.Sprintf("https://players.brightcove.net/%s/%s_default/index.min.js", embed.Account, embed.Player)
	}

	return embed, nil
}

func fetchBrightcovePolicyKey(ctx context.Context, client *http.Client, buildUrl, userAgent, referer string) (string, error) {
	body, err := fetchText(ctx, client, buildUrl, userAgent, referer)
	if err != nil {
		return "", fmt.Errorf("fetching player build: %w", err)
	}

	match := policyKeyPattern.FindStringSubmatch(body)
	if match == nil {
		return "", fmt.Errorf("no policy key found in player build %s", buildUrl)
	}

	return match[1], nil
}

type brightcoveVideo struct {
	Name    string `json:"name"`
	Sources []struct {
		Src  string `json:"src"`
		Type string `json:"type"`
	} `json:"sources"`
}

// hlsSource returns the video record's first HLS source URL.
func (v brightcoveVideo) hlsSource() string {
	for _, s := range v.Sources {
		if strings.HasSuffix(s.Src, ".m3u8") || s.Type == "application/vnd.apple.mpegurl" {
			return s.Src
		}
	}
	return ""
}

// fetchBrightcoveVideo asks Brightcove's playback API for a video's record,
// authenticating with the account's policy key in a bcov-policy header —
// the query-parameter form (?client_id=) is rejected with
// INVALID_POLICY_KEY, which is where the header name came from.
func fetchBrightcoveVideo(ctx context.Context, client *http.Client, policyKey, userAgent, referer string, embed brightcoveEmbed) (brightcoveVideo, error) {
	apiUrl := fmt.Sprintf("https://edge.api.brightcove.com/playback/v1/accounts/%s/videos/%s", embed.Account, embed.VideoId)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiUrl, nil)
	if err != nil {
		return brightcoveVideo{}, err
	}
	req.Header.Set("bcov-policy", policyKey)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return brightcoveVideo{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return brightcoveVideo{}, err
	}

	if resp.StatusCode != http.StatusOK {
		return brightcoveVideo{}, fmt.Errorf("playback API: unexpected status %d: %s", resp.StatusCode, truncateForLog(body))
	}

	var video brightcoveVideo
	if err := json.Unmarshal(body, &video); err != nil {
		return brightcoveVideo{}, fmt.Errorf("parsing playback API response: %w", err)
	}

	return video, nil
}

// truncateForLog caps a response body for inclusion in an error message.
func truncateForLog(body []byte) string {
	if len(body) > 200 {
		return string(body[:200]) + "..."
	}
	return string(body)
}

// channelSlugForPage derives a channel slug from an embedding page's URL:
// the host's first subdomain label when it has one (toronto.citynews.ca ->
// "toronto", so regional players under one provider get distinct channels),
// falling back to the path's last segment when the host is bare or www.
func channelSlugForPage(pageUrl string) string {
	parsed, err := url.Parse(pageUrl)
	if err != nil {
		return ""
	}

	labels := strings.Split(parsed.Hostname(), ".")
	if len(labels) > 2 {
		for _, label := range labels[:len(labels)-2] {
			if label != "www" {
				return label
			}
		}
	}

	return strings.TrimSuffix(path.Base(parsed.Path), ".html")
}
