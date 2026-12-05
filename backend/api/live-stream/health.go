package live_stream

import (
	"encoding/json"
	"net/http"
)

// SourceHealth is the admin-API shape of one source's health-tracker state.
type SourceHealth struct {
	// State is "ok", "failing" (failure streak in progress, inside the grace
	// period) or "down" (streak lasted past the grace period; the source is
	// being kept out of new playback sessions).
	State string `json:"state"`
	// Since is when the current failure streak started (RFC3339), absent when
	// the source is healthy.
	Since string `json:"since,omitempty"`
}

// HealthStatuses handles GET /api/live/stream/health and returns the
// health-tracker state of every source with a recorded failure streak.
// Sources absent from the map are healthy. The admin UI polls this to show
// which sources are unhealthy.
func (api *LiveStreamApi) HealthStatuses(w http.ResponseWriter, r *http.Request) {
	statuses := api.health.AllStatuses()

	response := make(map[string]SourceHealth, len(statuses))
	for sourceId, status := range statuses {
		response[sourceId] = SourceHealth{State: string(status.State), Since: status.Since}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
