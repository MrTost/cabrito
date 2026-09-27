package formiga

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// streamCheckMaxBody caps how much of a playlist response we read. Master
// playlists are small plain-text files even with many variants, so this is
// generous headroom, not a real-world limit.
const streamCheckMaxBody = 64 * 1024

// StreamCheck is what a live verification request against a candidate
// stream URL learns about it, beyond just "does it work".
type StreamCheck struct {
	OK bool
	// LatencyMs is the time-to-response for the verify request itself
	// (headers received, before the body is read) — a rough but free
	// responsiveness signal.
	LatencyMs int
	// Resolution is the highest-quality variant advertised by a master
	// playlist (e.g. "1920x1080"), or "" when the URL is a direct media
	// playlist (no variants to inspect) or no variant declares one.
	Resolution string
}

// checkStream confirms a URL is a live, fetchable HLS playlist right now —
// used by every task that ingests stream URls rather than trusting a regex
// match or a channel link blindly — and opportunistically reads a bit more
// of the body to learn its latency and best advertised resolution, signal
// used to rank sources for the same channel (see api/live-stream/master.go).
// applyHeaders lets each caller set whatever headers its source needs.
func checkStream(ctx context.Context, client *http.Client, streamUrl string, applyHeaders func(*http.Request)) StreamCheck {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamUrl, nil)
	if err != nil {
		return StreamCheck{}
	}
	if applyHeaders != nil {
		applyHeaders(req)
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return StreamCheck{}
	}
	latency := time.Since(start)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return StreamCheck{}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, streamCheckMaxBody))
	if err != nil || !strings.HasPrefix(string(body), "#EXTM3U") {
		return StreamCheck{}
	}

	return StreamCheck{
		OK:         true,
		LatencyMs:  int(latency.Milliseconds()),
		Resolution: bestResolution(body),
	}
}

var (
	streamInfLineRegex  = regexp.MustCompile(`(?m)^#EXT-X-STREAM-INF:(.*)$`)
	resolutionAttrRegex = regexp.MustCompile(`RESOLUTION=(\d+)x(\d+)`)
)

// bestResolution scans a master playlist's variants for the highest
// advertised resolution. A direct (non-master) playlist has none, so ""
// here is an expected outcome, not a failure.
func bestResolution(body []byte) string {
	var bestPixels int
	var best string

	for _, line := range streamInfLineRegex.FindAllSubmatch(body, -1) {
		match := resolutionAttrRegex.FindSubmatch(line[1])
		if match == nil {
			continue
		}

		width, _ := strconv.Atoi(string(match[1]))
		height, _ := strconv.Atoi(string(match[2]))
		if pixels := width * height; pixels > bestPixels {
			bestPixels = pixels
			best = fmt.Sprintf("%dx%d", width, height)
		}
	}

	return best
}
