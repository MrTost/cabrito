package formiga

import (
	"context"
	"fmt"
	"log"
	"time"
)

// sourceCleanupTaskId is the registry id (and schedule key) of the daily
// source-cleanup task.
const sourceCleanupTaskId = "source-cleanup"

// autoBlacklistAfter is how long a source must have been continuously down
// (persisted down_since) before the cleanup task acts on it: auto-blacklist
// if a crawler still offers it upstream, delete if no crawler does anymore.
const autoBlacklistAfter = 7 * 24 * time.Hour

// runSourceCleanup acts on sources that have been down for 7+ days straight,
// using each crawler provider's latest keep set (formiga_source_keep) to tell
// "still offered upstream" from "gone from upstream":
//
//   - gone from every provider's keep set → DELETE the source. The crawler is
//     the authority that it's truly retired; manual adds/imports have no keep
//     set and are never deleted by this task.
//   - still in some provider's keep set → auto-blacklist it (reason
//     'auto-unhealthy'), keeping the row and its channel link for when the
//     upstream feed recovers.
//
// The down clock (live_stream_source.down_since) is written by the proxy's
// health prober, so it accumulates across proxy restarts.
func runSourceCleanup(ctx context.Context, logger *log.Logger, deps TaskDeps) error {
	cutoff := time.Now().Add(-autoBlacklistAfter).UTC()

	aging, err := deps.LiveSources.SelectAgingDownSources(cutoff)
	if err != nil {
		return fmt.Errorf("selecting aging-down sources: %w", err)
	}
	if len(aging) == 0 {
		logger.Println("source-cleanup: no sources down for 7+ days, nothing to do")
		return nil
	}

	// Union of every provider's latest keep set — a source in ANY provider's
	// set is "still offered upstream" somewhere and must not be deleted.
	keeps, err := deps.SourceKeeps.ListSourceKeep()
	if err != nil {
		return fmt.Errorf("loading keep sets: %w", err)
	}
	stillOffered := make(map[string]string, len(keeps))
	for _, keep := range keeps {
		for _, sourceId := range keep.SourceIds {
			stillOffered[sourceId] = keep.ProviderId
		}
	}
	logger.Printf("source-cleanup: %d source(s) down 7+ days, %d provider keep set(s) loaded (%d source id(s))",
		len(aging), len(keeps), len(stillOffered))

	var deleted, blacklisted int
	for _, source := range aging {
		if err := ctx.Err(); err != nil {
			return err
		}

		if provider, ok := stillOffered[source.SourceId]; ok {
			updated, err := deps.LiveSources.SetBlacklisted(source.SourceId, true, "auto-unhealthy")
			if err != nil {
				logger.Printf("source-cleanup: failed to auto-blacklist %s: %v", source.SourceId, err)
				continue
			}
			if updated {
				blacklisted++
				logger.Printf("source-cleanup: auto-blacklisted %s (down since %s, still offered by %s)",
					source.SourceId, source.DownSince.Format(time.RFC3339), provider)
			}
			continue
		}

		if _, err := deps.LiveSources.Delete(source.SourceId); err != nil {
			logger.Printf("source-cleanup: failed to delete %s: %v", source.SourceId, err)
			continue
		}
		deleted++
		logger.Printf("source-cleanup: deleted %s (down since %s, gone from every crawler keep set)",
			source.SourceId, source.DownSince.Format(time.RFC3339))
	}

	logger.Printf("source-cleanup: done — %d deleted, %d auto-blacklisted", deleted, blacklisted)
	return nil
}
