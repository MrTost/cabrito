package formiga

import (
	live_stream_category "cabrito/database/live-stream-category"
	live_stream_channel "cabrito/database/live-stream-channel"
	live_stream_channel_category "cabrito/database/live-stream-channel-category"
	live_stream_source "cabrito/database/live-stream-source"
	formigadb "cabrito/formiga/db"
	"context"
	"log"
	"time"
)

// Task ids also double as the "kind" discriminator on
// cabrito.formiga_scrape_site rows, so a row says which task owns it.
const (
	siteScraperTaskId     = "site-scraper"
	iptvOrgDatabaseTaskId = "iptv-org-database"
	iptvOrgStreamsTaskId  = "iptv-org-streams"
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
// Tasks that don't touch the database (like the sample task) ignore it.
type TaskDeps struct {
	ScrapeSites           *formigadb.Persist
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
			Id:              "sample-task",
			Name:            "Sample Task",
			Description:     "Placeholder task that demonstrates scheduling, manual triggering, stopping, and per-execution logs.",
			DefaultCronExpr: "0 * * * *",
			Run:             runSampleTask,
		},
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
			DefaultCronExpr: "30 6 * * 0",
			Run: func(ctx context.Context, log *log.Logger) error {
				return runIptvOrgStreamsIngest(ctx, log, deps)
			},
		},
	}
}

func runSampleTask(ctx context.Context, log *log.Logger) error {
	for i := 1; i <= 5; i++ {
		select {
		case <-ctx.Done():
			log.Println("Stop requested, exiting early")
			return ctx.Err()
		case <-time.After(time.Second):
			log.Printf("Sample task step %d/5", i)
		}
	}

	log.Println("Sample task finished")
	return nil
}
