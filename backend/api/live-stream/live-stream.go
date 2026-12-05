package live_stream

import (
	"cabrito/cache"
	"cabrito/database"
	"cabrito/health"
	"cabrito/types"
	"context"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// PpvResolver re-resolves a fresh, signed ppv m3u8 on demand — the on-demand
// re-resolution the proxy does at play time so a stale stored indianservers.st
// token is refreshed instead of played. It's implemented by the formiga client
// (api/formiga, which dials formiga's HTTP resolver); nil disables ppv
// re-resolution, in which case ppv sources play via their stored URL as before.
type PpvResolver interface {
	ResolvePpv(ctx context.Context, req types.PpvResolveRequest) (*types.PpvResolveResponse, error)
}

type LiveStreamApi struct {
	db     *database.Persist
	cache  *cache.Cache
	health *health.Tracker
	ppv    PpvResolver

	// probeMu guards probeBackoff, the per-source re-probe scheduling state.
	probeMu      sync.Mutex
	probeBackoff map[string]probeState
}

// probeBaseInterval is the re-probe interval for a source's first failed
// probe; each consecutive failure doubles it (capped at probeMaxInterval) so
// a long-dead source is retried rarely instead of every tick forever. A
// source recovers by being probed successfully (or by a viewer's playback
// succeeding) — probing never gives up, it just slows down.
const (
	probeBaseInterval = 30 * time.Second
	probeMaxInterval  = 15 * time.Minute
)

// probeState is one source's re-probe schedule: how many consecutive probes
// have failed since the source went down, and when the next one is due.
type probeState struct {
	failures int
	nextAt   time.Time
}

func Create(db *database.Persist, ppv PpvResolver) *LiveStreamApi {
	api := &LiveStreamApi{
		db:           db,
		cache:        cache.NewCache(),
		health:       health.NewTracker(),
		ppv:          ppv,
		probeBackoff: make(map[string]probeState),
	}

	go api.runHealthProbe()

	return api
}

// probeBackoffDelay returns how long to wait before re-probing a source
// after `failures` consecutive failed probes: base * 2^failures, capped.
func probeBackoffDelay(failures int) time.Duration {
	delay := probeBaseInterval
	for range failures {
		delay *= 2
		if delay >= probeMaxInterval {
			return probeMaxInterval
		}
	}
	return delay
}

// runHealthProbe periodically re-checks sources currently flagged down so
// they can recover without needing an active viewer to stumble into them.
// Each source is probed at its own exponential-backoff schedule (see
// probeBackoffDelay); the first probe after going down happens on the tick
// after the grace period elapses, as before.
func (api *LiveStreamApi) runHealthProbe() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now()
		down := api.health.DownSourceIds()
		api.pruneProbeState(down)

		for _, sourceId := range down {
			if !api.probeDue(sourceId, now) {
				continue
			}

			source, err := api.db.LiveStreamSource.GetBySourceId(sourceId)
			if err != nil {
				continue
			}

			if api.probeSource(&source) {
				api.health.RecordSuccess(sourceId)
				api.clearProbeState(sourceId)
				api.clearDownSince(sourceId)
				log.Printf("health: source %s recovered", sourceId)
			} else {
				api.noteProbeFailure(sourceId, now)
				api.persistHealthClock(sourceId)
			}
		}
	}
}

// clearDownSince clears the source's persisted outage clock after a
// successful fetch (playback path or probe). Best-effort: a DB hiccup here
// must not break playback health.
func (api *LiveStreamApi) clearDownSince(sourceId string) {
	if err := api.db.LiveStreamSource.ClearDownSince(sourceId); err != nil {
		log.Printf("health: failed to clear down_since for %s: %v", sourceId, err)
	}
}

// persistHealthClock writes the tracker's outage streak start onto the source
// row (down_since) once the streak is past the grace period, so the 7-day
// auto-blacklist/delete rule survives proxy restarts. A blip inside the grace
// period doesn't start the clock. Best-effort, like clearDownSince.
func (api *LiveStreamApi) persistHealthClock(sourceId string) {
	startedAt, failing := api.health.StreakStart(sourceId)
	if !failing || time.Since(startedAt) < health.GracePeriod {
		return
	}

	if err := api.db.LiveStreamSource.SetDownSince(sourceId, startedAt); err != nil {
		log.Printf("health: failed to persist down_since for %s: %v", sourceId, err)
	}
}

// probeDue reports whether a source's backoff schedule says to probe it now.
// A source with no recorded probe state (just went down) is due immediately.
func (api *LiveStreamApi) probeDue(sourceId string, now time.Time) bool {
	api.probeMu.Lock()
	defer api.probeMu.Unlock()

	state, exists := api.probeBackoff[sourceId]
	return !exists || !now.Before(state.nextAt)
}

// noteProbeFailure records a failed probe and schedules the next one with
// exponential backoff.
func (api *LiveStreamApi) noteProbeFailure(sourceId string, now time.Time) {
	api.probeMu.Lock()
	defer api.probeMu.Unlock()

	state := api.probeBackoff[sourceId]
	state.failures++
	state.nextAt = now.Add(probeBackoffDelay(state.failures))
	api.probeBackoff[sourceId] = state
}

// clearProbeState drops a source's backoff schedule — called when it
// recovers, so a future outage starts probing at full rate again.
func (api *LiveStreamApi) clearProbeState(sourceId string) {
	api.probeMu.Lock()
	defer api.probeMu.Unlock()

	delete(api.probeBackoff, sourceId)
}

// pruneProbeState drops backoff state for sources no longer flagged down —
// e.g. recovered via a viewer's playback rather than the probe itself.
func (api *LiveStreamApi) pruneProbeState(down []string) {
	stillDown := make(map[string]bool, len(down))
	for _, sourceId := range down {
		stillDown[sourceId] = true
	}

	api.probeMu.Lock()
	defer api.probeMu.Unlock()

	for sourceId := range api.probeBackoff {
		if !stillDown[sourceId] {
			delete(api.probeBackoff, sourceId)
		}
	}
}

func (api *LiveStreamApi) probeSource(source *types.LiveStreamSource) bool {
	// A ppv source carries a time-boxed indianservers token, so probe a freshly
	// resolved m3u8, not the (possibly stale) stored URL — otherwise ppv sources
	// get flagged down and skipped in Master even when a re-resolve would fix
	// them.
	if source.ProviderId == "ppv" && api.ppv != nil {
		if fresh, ok := api.resolvePpvSource(context.Background(), *source); ok {
			*source = fresh
		}
	}

	sourceUrl, err := url.JoinPath(source.SourceUrl, source.SourceFile)
	if err != nil {
		return false
	}

	client := &http.Client{Timeout: 10 * time.Second}

	req, err := http.NewRequest("GET", sourceUrl, nil)
	if err != nil {
		return false
	}
	req.Header = source.SourceHeaders

	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
