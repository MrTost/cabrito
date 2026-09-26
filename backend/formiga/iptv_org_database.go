package formiga

import (
	"bytes"
	"cabrito/types"
	"context"
	"encoding/csv"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	formigadb "cabrito/formiga/db"

	"github.com/disintegration/imaging"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// runIptvOrgDatabaseIngest pulls channel and category metadata from one or
// more iptv-org/database-shaped sources (categories.csv + channels.csv under
// a base URL) and upserts them into the channel catalog, downloading logos
// locally along the way. Which sources to pull, and any country/category
// allowlist, is entirely DB-driven (cabrito.formiga_scrape_site, kind =
// iptv-org-database) — this file only knows how to parse that CSV shape.
func runIptvOrgDatabaseIngest(ctx context.Context, logger *log.Logger, deps TaskDeps) error {
	sites, err := deps.ScrapeSites.ListEnabledScrapeSites(iptvOrgDatabaseTaskId)
	if err != nil {
		return fmt.Errorf("loading ingest sources: %w", err)
	}
	if len(sites) == 0 {
		logger.Println("no iptv-org database sources configured, nothing to do")
		return nil
	}

	client := &http.Client{Timeout: 30 * time.Second}

	for i := range sites {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := ingestIptvOrgSite(ctx, client, deps, &sites[i], logger); err != nil {
			logger.Printf("%s: %v", sites[i].Name, err)
		}
	}

	return nil
}

func ingestIptvOrgSite(ctx context.Context, client *http.Client, deps TaskDeps, site *formigadb.ScrapeSite, logger *log.Logger) error {
	base := strings.TrimRight(site.BaseUrl, "/")

	categoriesSynced, err := ingestIptvOrgCategories(ctx, client, deps, base+"/categories.csv", site.UserAgent)
	if err != nil {
		return fmt.Errorf("categories: %w", err)
	}
	logger.Printf("%s: synced %d categories", site.Name, categoriesSynced)

	// Logos live in their own CSV (one channel can have several: different
	// formats/sizes/feeds), keyed by iptv-org's own channel id — cross
	// referenced by original id before we regenerate channel.Id below.
	logoUrls, err := fetchLogoUrls(ctx, client, base+"/logos.csv", site.UserAgent)
	if err != nil {
		return fmt.Errorf("logos: %w", err)
	}

	// The category catalog is always ingested in full (it's tiny), even
	// though channels are filtered below — live_stream_channel_category has
	// an FK to live_stream_category, so a channel's category must already
	// exist there regardless of which channels get filtered out.
	countries := toSet(site.Countries)
	categoryFilter := toSet(site.Categories)

	updated, linked, logos, skipped, err := ingestIptvOrgChannels(ctx, client, deps, base+"/channels.csv", site.UserAgent, countries, categoryFilter, logoUrls, logger)
	if err != nil {
		return fmt.Errorf("channels: %w", err)
	}

	logger.Printf("%s: %d channels updated, %d category links, %d logos downloaded, %d skipped", site.Name, updated, linked, logos, skipped)
	return nil
}

func ingestIptvOrgCategories(ctx context.Context, client *http.Client, deps TaskDeps, url, userAgent string) (int, error) {
	body, err := fetchBytes(ctx, client, url, userAgent)
	if err != nil {
		return 0, err
	}

	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1 // columns have grown over time (id,name,description); read whatever's there

	if _, err := reader.Read(); err != nil { // header
		return 0, fmt.Errorf("reading header: %w", err)
	}

	count := 0
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return count, fmt.Errorf("reading record: %w", err)
		}
		if len(record) < 2 {
			continue
		}

		category := types.IptvOrgCategory{Id: record[0], Name: record[1]}
		if err := deps.LiveCategories.Save(&category); err != nil {
			log.Printf("formiga: iptv-org category %s: %v", category.Id, err)
			continue
		}
		count++
	}

	return count, nil
}

// idNonAlnum strips everything but letters and digits when building a
// channel id.
var idNonAlnum = regexp.MustCompile("[^a-zA-Z0-9]+")

// channels.csv columns, current as of this writing:
// id,name,alt_names,network,owners,country,categories,is_nsfw,launched,closed,replaced_by,website
// Older cabrito code (backend/api/live/iptvOrg.go, deprecated) targeted an
// older shape with more columns (subdivision, city, logo, ...); those moved
// out to their own CSVs (subdivisions.csv, cities.csv, logos.csv) upstream.
const minChannelColumns = 12

func ingestIptvOrgChannels(ctx context.Context, client *http.Client, deps TaskDeps, url, userAgent string, countries, categoryFilter map[string]bool, logoUrls map[string]string, logger *log.Logger) (updated, linked, logos, skipped int, err error) {
	body, err := fetchBytes(ctx, client, url, userAgent)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1 // tolerate the column count growing again later

	if _, err := reader.Read(); err != nil { // header
		return 0, 0, 0, 0, fmt.Errorf("reading header: %w", err)
	}

	caser := cases.Title(language.English)
	var keptOldLogo, missingLogo int

	for {
		if err := ctx.Err(); err != nil {
			return updated, linked, logos, skipped, err
		}

		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			logger.Printf("channel row: %v", err)
			skipped++
			continue
		}
		if len(record) < minChannelColumns {
			skipped++
			continue
		}

		originalId := record[0]
		channel := types.IptvOrgChannel{
			Id:          originalId,
			Name:        record[1],
			AltNames:    record[2],
			Network:     record[3],
			Owners:      record[4],
			Country:     record[5],
			Categories:  record[6],
			IsNsfw:      record[7],
			Launched:    record[8],
			Closed:      record[9],
			Replaced_by: record[10],
			Website:     record[11],
			Logo:        logoUrls[originalId],
		}

		// iptv-org uses "UK"; cabrito's country table uses ISO "GB".
		if channel.Country == "UK" {
			channel.Country = "GB"
		}

		if len(countries) > 0 && !countries[channel.Country] {
			skipped++
			continue
		}

		channelCategories := splitNonEmpty(channel.Categories, ";")
		if len(categoryFilter) > 0 && !anyMatch(channelCategories, categoryFilter) {
			skipped++
			continue
		}

		// The id is regenerated from country+name rather than kept as
		// iptv-org's own id, by design: it lets other metadata sources
		// converge on the same channel later instead of creating a
		// duplicate when they describe the same real-world channel. A
		// collision here is intentional and just updates the channel.
		channel.Id = idNonAlnum.ReplaceAllString(strings.ReplaceAll(caser.String(channel.Country)+caser.String(channel.Name), " ", ""), "")
		if channel.Id == "" {
			skipped++
			continue
		}

		if err := deps.LiveChannels.Save(&channel); err != nil {
			logger.Printf("%s: failed to save: %v", channel.Name, err)
			skipped++
			continue
		}
		updated++

		for _, categoryId := range channelCategories {
			if err := deps.LiveChannelCategories.Save(channel.Id, categoryId); err != nil {
				logger.Printf("%s: failed to link category %s: %v", channel.Name, categoryId, err)
				continue
			}
			linked++
		}

		if channel.Logo != "" {
			logoPath := channelLogoPath(&channel)
			hadExisting := fileExists(logoPath)

			if err := downloadChannelLogo(ctx, &channel, logoPath); err != nil {
				if hadExisting {
					// Fetch failed (dead link, rate limited even after
					// retries, ...) — keep whatever we already had rather
					// than leaving the channel with no logo at all.
					keptOldLogo++
				} else {
					logger.Printf("%s: logo: %v", channel.Name, err)
					missingLogo++
				}
			} else {
				logos++
			}
			sleepBetweenLogoRequests(ctx)
		}
	}

	logger.Printf("logos: %d replaced/downloaded, %d kept from before (fetch failed), %d have none", logos, keptOldLogo, missingLogo)

	return updated, linked, logos, skipped, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// logoRequestInterval caps how fast we hit logo hosts (mostly a handful of
// image CDNs shared across many channels) — without it, a full run makes
// thousands of requests in a few seconds and gets 429'd.
const logoRequestInterval = 200 * time.Millisecond

func sleepBetweenLogoRequests(ctx context.Context) {
	select {
	case <-time.After(logoRequestInterval):
	case <-ctx.Done():
	}
}

func channelLogoPath(channel *types.IptvOrgChannel) string {
	return filepath.Join("data", "live", "channel-logo", channel.Country, channel.Id+".png")
}

// downloadChannelLogo fetches a channel's logo and hosts it locally as a
// small PNG, so playback doesn't depend on a third party staying up. Served
// back out at /data/... by cabrito's static file handler (see main.go).
// Retries a few times, with backoff, specifically on 429 (rate limited).
func downloadChannelLogo(ctx context.Context, channel *types.IptvOrgChannel, filePath string) error {
	const maxAttempts = 4

	client := &http.Client{Timeout: 10 * time.Second}

	var img image.Image
	for attempt := 1; ; attempt++ {
		resp, err := fetchLogoOnce(ctx, client, channel.Logo)
		if err != nil {
			return err
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			resp.Body.Close()
			if attempt >= maxAttempts {
				return fmt.Errorf("rate limited after %d attempts", attempt)
			}
			if err := waitForRetry(ctx, resp, attempt); err != nil {
				return err
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("unexpected status %d", resp.StatusCode)
		}

		decoded, _, err := image.Decode(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("decoding image: %w", err)
		}
		img = decoded
		break
	}

	resized := imaging.Resize(img, 0, 32, imaging.Lanczos)

	if err := os.MkdirAll(filepath.Dir(filePath), os.ModePerm); err != nil {
		return err
	}

	outFile, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	return png.Encode(outFile, resized)
}

func fetchLogoOnce(ctx context.Context, client *http.Client, logoUrl string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, logoUrl, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "*/*")

	return client.Do(req)
}

// waitForRetry backs off after a 429: honors Retry-After when the host sends
// one, otherwise waits an increasing delay (1s, 2s, 4s, ...).
func waitForRetry(ctx context.Context, resp *http.Response, attempt int) error {
	delay := time.Duration(1<<uint(attempt-1)) * time.Second
	if retryAfter := resp.Header.Get("Retry-After"); retryAfter != "" {
		if seconds, err := strconv.Atoi(retryAfter); err == nil {
			delay = time.Duration(seconds) * time.Second
		}
	}

	select {
	case <-time.After(delay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// fetchLogoUrls reads logos.csv (channel,feed,in_use,tags,width,height,format,url)
// and returns one raster logo URL per channel id. A channel can have several
// rows (different feeds, formats, sizes); this keeps the first row that's
// the main feed (feed == "") in a format Go's image package can decode.
func fetchLogoUrls(ctx context.Context, client *http.Client, url, userAgent string) (map[string]string, error) {
	body, err := fetchBytes(ctx, client, url, userAgent)
	if err != nil {
		return nil, err
	}

	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1

	if _, err := reader.Read(); err != nil { // header
		return nil, fmt.Errorf("reading header: %w", err)
	}

	const minLogoColumns = 8
	logos := make(map[string]string)

	for {
		if err := ctx.Err(); err != nil {
			return logos, err
		}

		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(record) < minLogoColumns {
			continue
		}

		channelId, feed, inUse, format, logoUrl := record[0], record[1], record[2], record[6], record[7]

		if _, exists := logos[channelId]; exists {
			continue
		}
		if feed != "" || inUse == "FALSE" || !isRasterFormat(format) {
			continue
		}

		logos[channelId] = logoUrl
	}

	return logos, nil
}

func isRasterFormat(format string) bool {
	switch strings.ToUpper(format) {
	case "PNG", "JPEG", "JPG", "GIF":
		return true
	default:
		return false
	}
}

func fetchBytes(ctx context.Context, client *http.Client, url, userAgent string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d for %s", resp.StatusCode, url)
	}

	return io.ReadAll(resp.Body)
}

func toSet(values []string) map[string]bool {
	if len(values) == 0 {
		return nil
	}
	set := make(map[string]bool, len(values))
	for _, v := range values {
		set[v] = true
	}
	return set
}

func splitNonEmpty(value, sep string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, sep)
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func anyMatch(values []string, set map[string]bool) bool {
	for _, v := range values {
		if set[v] {
			return true
		}
	}
	return false
}
