package formiga

import (
	pb "cabrito/formiga/rpc"
	"fmt"
	"net/http"
	"time"
)

// StreamLogs handles GET /api/formiga/logs: formiga's own process log,
// tailed the same way cabrito's /api/admin/logs is.
func (api *Api) StreamLogs(w http.ResponseWriter, r *http.Request) {
	stream, err := api.client.StreamLogs(r.Context(), &pb.StreamLogsRequest{})
	if writeGrpcError(w, err) {
		return
	}

	pipeLogLines(r, w, stream)
}

// StreamExecutionLog handles GET /api/formiga/executions/{executionId}/logs:
// that one execution's log lines, replayed then followed live if it's still
// running.
func (api *Api) StreamExecutionLog(w http.ResponseWriter, r *http.Request) {
	stream, err := api.client.StreamExecutionLog(r.Context(), &pb.StreamExecutionLogRequest{
		ExecutionId: r.PathValue("executionId"),
	})
	if writeGrpcError(w, err) {
		return
	}

	pipeLogLines(r, w, stream)
}

type logLineReceiver interface {
	Recv() (*pb.LogLine, error)
}

// pipeLogLines forwards a gRPC server-streaming log feed to the browser over
// SSE. Recv() has to run on its own goroutine so a heartbeat can still reach
// the client during quiet periods (Recv blocks until formiga sends a line).
func pipeLogLines(r *http.Request, w http.ResponseWriter, stream logLineReceiver) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	controller := http.NewResponseController(w)

	lines := make(chan string)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			line, err := stream.Recv()
			if err != nil {
				return
			}
			select {
			case lines <- line.GetText():
			case <-r.Context().Done():
				return
			}
		}
	}()

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case line := <-lines:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", line); err != nil {
				return
			}
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
		}

		if err := controller.Flush(); err != nil {
			return
		}
	}
}
