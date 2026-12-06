package live_stream

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
)

func (api *LiveStreamApi) Segment(w http.ResponseWriter, r *http.Request) {
	log.Printf("")

	channelId := r.PathValue("channelId")
	sourceId := r.PathValue("sourceId")
	filename := r.PathValue("filename")

	log.Printf("Openning segment stream: %s - %s - %s", channelId, sourceId, filename)

	if channelId == "" {
		http.Error(w, "Must have channel id", http.StatusInternalServerError)
		return
	}
	if sourceId == "" {
		http.Error(w, "Must have source id", http.StatusInternalServerError)
		return
	}
	if filename == "" {
		http.Error(w, "Must have filemane", http.StatusInternalServerError)
		return
	}

	liveStreamProxy, err := decodeLiveStreamProxy(r.URL.Query().Get("proxy"))
	if err != nil {
		http.Error(w, "Must have proxy query param", http.StatusInternalServerError)
		return
	}

	client := &http.Client{}

	log.Printf("URL: %s", liveStreamProxy.Url)

	req, err := http.NewRequest("GET", liveStreamProxy.Url, nil)
	if err != nil {
		http.Error(w, "Error creating request", http.StatusInternalServerError)
		return
	}

	req.Header = liveStreamProxy.Headers

	// Make a GET request to the HLS endpoint
	resp, err := client.Do(req)
	if err != nil {
		api.health.RecordFailure(sourceId)
		http.Error(w, "Failed to fetch HLS file", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	log.Printf("Segment Response: %d - %s", resp.StatusCode, resp.Request.URL.String())

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		api.health.RecordFailure(sourceId)
	} else {
		api.health.RecordSuccess(sourceId)
		api.clearDownSince(sourceId)
	}

	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}

	// Write the response body to the client. A broken pipe here is the
	// player cancelling/abandoning the fetch (seeking, switching rendition,
	// closing) — normal during playback, not an error worth a log line, and
	// there's no longer any point (or ability) to write an error response:
	// the connection is gone, and calling http.Error after the partial write
	// would just log a superfluous WriteHeader.
	if _, err := io.Copy(w, resp.Body); err != nil {
		if !isClientGone(err) {
			log.Print("Error copying body to response", err)
		}
		return
	}
}

// isClientGone reports whether a copy/write error is the client disconnecting
// (broken pipe / connection reset) rather than a server-side failure.
func isClientGone(err error) bool {
	return errors.Is(err, io.ErrClosedPipe) ||
		strings.Contains(err.Error(), "broken pipe") ||
		strings.Contains(err.Error(), "connection reset by peer")
}
