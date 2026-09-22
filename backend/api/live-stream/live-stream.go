package live_stream

import (
	"cabrito/cache"
	"cabrito/database"
	"cabrito/health"
	"cabrito/types"
	"log"
	"net/http"
	"net/url"
	"time"
)

type LiveStreamApi struct {
	db     *database.Persist
	cache  *cache.Cache
	health *health.Tracker
}

func Create(db *database.Persist) *LiveStreamApi {
	api := &LiveStreamApi{
		db:     db,
		cache:  cache.NewCache(),
		health: health.NewTracker(),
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

			if probeSource(&source) {
				api.health.RecordSuccess(sourceId)
				log.Printf("health: source %s recovered", sourceId)
			}
		}
	}
}

func probeSource(source *types.LiveStreamSource) bool {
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
