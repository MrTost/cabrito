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
}

func Create(db *database.Persist, ppv PpvResolver) *LiveStreamApi {
	api := &LiveStreamApi{
		db:     db,
		cache:  cache.NewCache(),
		health: health.NewTracker(),
		ppv:    ppv,
	}

	go api.runHealthProbe()

	return api
}

// runHealthProbe periodically re-checks sources currently flagged down so
// they can recover without needing an active viewer to stumble into them.
func (api *LiveStreamApi) runHealthProbe() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		for _, sourceId := range api.health.DownSourceIds() {
			source, err := api.db.LiveStreamSource.GetBySourceId(sourceId)
			if err != nil {
				continue
			}

			if api.probeSource(&source) {
				api.health.RecordSuccess(sourceId)
				log.Printf("health: source %s recovered", sourceId)
			}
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
