package formiga

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// streamCheckMaxBody caps how much of a playlist response we read. Master
// playlists are small plain-text files even with many variants, so this is
// generous headroom, not a real-world limit.
const streamCheckMaxBody = 64 * 1024

// segmentCheckBytes is how much of the first media segment we fetch to prove
// the stream carries actual video. A live TS segment is tens-to-hundreds of
// KB; a dead-at-content feed (the Astra satellite case that prompted this)
// answers 200 with a single 188-byte null packet, so anything at or below one
// TS packet is a stub, not a stream.
const segmentCheckBytes = 4096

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

	// A 200 with an #EXTM3U body only proves the playlist endpoint answers —
	// some feeds serve valid-looking playlists whose segments are empty stubs
	// (188-byte TS null packets), which play as a black screen forever. Fetch
	// the first media segment and require real bytes before calling the stream
	// OK. Best-effort: a segment fetch that errors out (timeout, TLS quirk)
	// shouldn't fail an otherwise-working stream, so only a definitively empty
	// stub counts as a failure.
	if !segmentHasContent(ctx, client, resp.Request.URL, body, applyHeaders) {
		return StreamCheck{}
	}

	return StreamCheck{
		OK:         true,
		LatencyMs:  int(latency.Milliseconds()),
		Resolution: bestResolution(body),
	}
}

// segmentHasContent fetches a bounded prefix of the playlist's first media
// segment and reports whether it carries more than a single null TS packet.
// Returns true when no segment could be identified or fetched (we can't prove
// it's broken, so we don't fail it) — only a definitively stub-sized response
// is a failure.
//
// A master playlist's first URI is usually another *playlist* (a variant), not
// a segment, so the first hop is followed until a non-playlist (media) URL is
// reached — at most a couple of hops, since real chains are master → media →
// segment.
func segmentHasContent(ctx context.Context, client *http.Client, playlistUrl *url.URL, playlistBody []byte, applyHeaders func(*http.Request)) bool {
	currentUrl := playlistUrl
	currentBody := playlistBody

	for hop := 0; hop < 3; hop++ {
		nextUrl := firstSegmentUrl(currentUrl, currentBody)
		if nextUrl == nil {
			return true
		}

		resp, err := fetchSegment(ctx, client, nextUrl, applyHeaders)
		if err != nil {
			return true
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, segmentCheckBytes))
		resp.Body.Close()
		if err != nil {
			return true
		}

		// Still a playlist? Follow it (master → media variant).
		if len(body) > 0 && body[0] == '#' {
			currentUrl = nextUrl
			currentBody = body
			continue
		}

		// A non-200 (e.g. a variant URL that rotated out between the master
		// fetch and this one) or a body that isn't a transport stream is
		// inconclusive, not proof of a dead feed — stay permissive. Only a
		// definitively stub-sized TS response fails the check.
		if resp.StatusCode != http.StatusOK || len(body) == 0 || body[0] != 0x47 {
			return true
		}

		// One TS packet is 188 bytes; a real segment is many packets.
		// Anything at or below a single packet (and especially all-null
		// payload) is a stub.
		return len(body) > 188 && !isNullPacketRun(body)
	}

	// Too many playlist hops to resolve — stay permissive.
	return true
}

// fetchSegment GETs a URL with the caller's headers, returning the response
// for the caller to read and close.
func fetchSegment(ctx context.Context, client *http.Client, target *url.URL, applyHeaders func(*http.Request)) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	if applyHeaders != nil {
		applyHeaders(req)
	}
	return client.Do(req)
}

// firstSegmentUrl resolves the first media/segment URI from a playlist body
// against the playlist's own URL. Handles both master playlists (first
// #EXT-X-STREAM-INF variant) and media playlists (first non-comment line).
// Returns nil when the playlist advertises nothing fetchable.
func firstSegmentUrl(playlistUrl *url.URL, body []byte) *url.URL {
	if playlistUrl == nil {
		return nil
	}

	var uri string
	lines := strings.Split(string(body), "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF") && i+1 < len(lines) {
			uri = strings.TrimSpace(lines[i+1])
			break
		}
		if uri == "" && line != "" && !strings.HasPrefix(line, "#") {
			uri = line
		}
	}
	if uri == "" {
		return nil
	}

	ref, err := url.Parse(uri)
	if err != nil {
		return nil
	}
	return playlistUrl.ResolveReference(ref)
}

// isNullPacketRun reports whether a byte prefix is entirely TS null packets
// (0x47 sync byte followed by an all-zero payload) — the signature of a
// dead-at-content feed serving stubs.
func isNullPacketRun(prefix []byte) bool {
	if len(prefix) < 188 {
		return true
	}
	for off := 0; off+188 <= len(prefix); off += 188 {
		packet := prefix[off : off+188]
		if packet[0] != 0x47 {
			return false
		}
		for _, b := range packet[1:] {
			if b != 0 {
				return false
			}
		}
	}
	return true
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
