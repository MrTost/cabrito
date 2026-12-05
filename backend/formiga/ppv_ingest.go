package formiga

// ppv_ingest.go
//
// RunPpvIngestOnce is the one-shot entry for `cabrito-server ppv-ingest`: it
// opens the DB, builds the task deps, and runs the ppv catalog ingest exactly
// once, then returns so the process exits. It's how you validate or refresh the
// catalog without starting the long-lived formiga daemon (which runs the same
// task on its 3h cron). Flags:
//
//	--limit=N     resolve at most N events. A partial run, so stale cleanup is
//	              skipped — a partial keep set would wrongly delete live events.
//	--no-cleanup  skip the stale-prune even on a full run.

import (
	"cabrito/database"
	formigadb "cabrito/formiga/db"
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

func RunPpvIngestOnce(args []string) error {
	limit := 0
	cleanup := true
	for _, a := range args {
		switch {
		case a == "--no-cleanup":
			cleanup = false
		case strings.HasPrefix(a, "--limit="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--limit="))
			if err != nil {
				return fmt.Errorf("bad --limit: %w", err)
			}
			limit = n
		default:
			return fmt.Errorf("unknown flag %q (expected --limit=N and/or --no-cleanup)", a)
		}
	}

	// Mirror formiga.Run's DB wiring, but run one ingest and return.
	database.RunMigration()
	catalog, pool := database.Create()
	defer pool.Close()
	db := formigadb.Create(pool)

	deps := TaskDeps{
		ScrapeSites:           db,
		LiveSources:           catalog.LiveStreamSource,
		LiveChannels:          catalog.LiveStreamChannel,
		LiveCategories:        catalog.LiveStreamCategory,
		LiveChannelCategories: catalog.LiveStreamChannelCategory,
	}

	logger := log.New(os.Stderr, "ppv-ingest ", log.LstdFlags)
	if limit > 0 {
		logger.Printf("ppv-ingest: partial run (limit=%d) — stale cleanup disabled", limit)
	} else if !cleanup {
		logger.Println("ppv-ingest: full run with --no-cleanup — stale events kept")
	}

	return runPpvIngest(context.Background(), logger, deps, limit, cleanup)
}
