package admin

import (
	"cabrito/logstream"
	"fmt"
	"net/http"
	"time"
)

// StreamLogs handles GET /api/admin/logs as a server-sent event stream: the
// recent log history first, then each new line as it is written.
func (api *AdminApi) StreamLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	controller := http.NewResponseController(w)

	history, lines, cancel := logstream.Default.Subscribe()
	defer cancel()

	for _, line := range history {
		fmt.Fprintf(w, "data: %s\n\n", line)
	}
	if err := controller.Flush(); err != nil {
		return
	}

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case line := <-lines:
			fmt.Fprintf(w, "data: %s\n\n", line)
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
		}

		if err := controller.Flush(); err != nil {
			return
		}
	}
}
