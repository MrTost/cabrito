package formiga

import (
	live_stream_category "cabrito/database/live-stream-category"
	live_stream_channel "cabrito/database/live-stream-channel"
	live_stream_channel_category "cabrito/database/live-stream-channel-category"
	live_stream_source "cabrito/database/live-stream-source"
	formigadb "cabrito/formiga/db"
	"context"
	"log"
)

// Task ids also double as the "kind" discriminator on
// cabrito.formiga_scrape_site rows, so a row says which task owns it.
const (
	siteScraperTaskId     = "site-scraper"
	iptvOrgDatabaseTaskId = "iptv-org-database"
	iptvOrgStreamsTaskId  = "iptv-org-streams"
	brightcoveTaskId      = "brightcove"
)

// Task is a unit of work formiga can schedule or trigger manually. Run
// should check ctx and return promptly when it's cancelled (Stop).
type Task struct {
	Id          string
	Name        string
	Description string
	// DefaultCronExpr is used until a schedule override is saved for this task.
	DefaultCronExpr string
	Run             func(ctx context.Context, log *log.Logger) error
}

// TaskDeps bundles the persistence layers a Task's Run closure may need.
type TaskDeps struct {
	ScrapeSites           *formigadb.Persist
	SourceKeeps           *formigadb.Persist
	LiveSources           *live_stream_source.Persist
	LiveChannels          *live_stream_channel.Persist
	LiveCategories        *live_stream_category.Persist
	LiveChannelCategories *live_stream_channel_category.Persist
}

// buildRegistry lists every task formiga knows about, in display/schedule
// order.
func buildRegistry(deps TaskDeps) []Task {
	return []Task{
		{
			Id:              siteScraperTaskId,
			Name:            "Site Scraper",
			Description:     "Crawls the sites configured in cabrito.formiga_scrape_site for working .m3u8 stream URLs and upserts them into live_stream_source.",
			DefaultCronExpr: "*/30 * * * *",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runSiteScraper(ctx, log, deps)
			},
		},
		{
			Id:              brightcoveTaskId,
			Name:            "Brightcove Stream Ingest",
			Description:     "Resolves the current m3u8 URL behind pages that embed a Brightcove player (formiga_scrape_site rows with kind = brightcove) and upserts it into live_stream_source.",
			DefaultCronExpr: "*/30 * * * *",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runBrightcoveIngest(ctx, log, deps)
			},
		},
		{
			Id:              ppvTaskId,
			Name:            "PPV Live Ingest",
			Description:     "Fetches ppv.st's Live Now list (api.ppv.st/api/streams) and ingests each currently-live event into the catalog: a 'PPV | <Category>' group per event category, the event's channel (name + ppv logo) linked into it, and the event's m3u8 (resolved via a headless-browser helper) as a source. Ended events are dropped each run. Refreshes every 3h.",
			DefaultCronExpr: "0 */3 * * *",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runPpvIngest(ctx, log, deps, 0, true)
			},
		},
		{
			Id:              iptvOrgDatabaseTaskId,
			Name:            "IPTV-Org Database Ingest",
			Description:     "Ingests channel and category metadata (and downloads logos) from the iptv-org/database GitHub repo into the channel catalog.",
			DefaultCronExpr: "0 6 * * 0",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runIptvOrgDatabaseIngest(ctx, log, deps)
			},
		},
		{
			Id:              iptvOrgStreamsTaskId,
			Name:            "IPTV-Org Streams Ingest",
			Description:     "Ingests per-country stream playlists from the iptv-org/iptv GitHub repo, matching entries to existing channels where possible and upserting them into live_stream_source.",
			DefaultCronExpr: "0 3 * * *",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runIptvOrgStreamsIngest(ctx, log, deps)
			},
		},
		{
			Id:              sourceCleanupTaskId,
			Name:            "Source Cleanup",
			Description:     "Acts on sources down 7+ days (per the proxy's persisted down_since clock): deletes them when no crawler's latest keep set offers them anymore, auto-blacklists them (reason 'auto-unhealthy') when one still does. Manual adds/imports are never deleted.",
			DefaultCronExpr: "0 4 * * *",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runSourceCleanup(ctx, log, deps)
			},
		},
	}
}
