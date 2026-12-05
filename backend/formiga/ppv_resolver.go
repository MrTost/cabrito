package formiga

// ppv_resolver.go
//
// The ppv.st "Live Now" items never carry their m3u8 in the API — the
// api.ppv.st/api/streams record has an empty "m3u8" field and only an
// "iframe" URL (https://<embed-host>/embed/<uri_name>). The real, signed,
// time-boxed playlist lives behind the embed page, which POSTs the uri to
// <embed-host>/fetch and decodes the obfuscated reply with a rotating WASM
// runtime (js/wasm/gasm.wasm, ~163KB) before handing the URL to JW Player.
//
// This file reproduces that resolution in pure Go. The request side is
// fully pinned down from a captured HAR and is reliable. The response decode
// is the part that is genuinely hard: the blob is protobuf-framed and its
// main field is XOR-obfuscated with a key we cannot derive from a stale
// capture, so decodePpvFetch tries a battery of decodes and returns the
// first that yields a plausible .m3u8 URL. When it cannot, it returns a
// *PpvDecodeError carrying the raw reply so a future run (on a host that can
// reach the embed network) can be diffed against a known-good URL and the
// exact keystream/algorithm pinned. See tmp/ppv/RECON.md §2 and the
// CALIBRATION notes below.
//
// What is validated: the api.ppv.st list + per-event metadata + the /fetch
// request shape + the checkStream/save pipeline. What is NOT yet validated:
// the decode of a live /fetch reply, because the embed network is unreachable
// from the dev box (see RECON.md §3). The decode is written to be correct by
// construction where possible and to fail loudly + usefully elsewhere.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ppvFetchBodyPrefix is the leading bytes the embed's /fetch request prepends
// to the uri_name. A captured HAR shows content-length 24 for the 22-char uri
// "cfl/2026-10-12/ssk-mtl", i.e. a two-byte \r\n prefix. It's a constant here
// (not a per-event thing) but kept as a var so a live calibration can flip it
// to \n or empty without touching the call site.
var ppvFetchBodyPrefix = "\r\n"

// ppvDecodeXorKey is the 15-byte key used to XOR-decode ppv.st's *ad* config
// (window['ZpQw9XkLmN8c3vR3']) — recovered from the embed HTML. It is NOT
// necessarily the key for the /fetch response; it's tried first because it's
// the only key we have observed, then a range of fallbacks.
const ppvDecodeXorKey = "xR9tB2pL6q7MwVe"

// ppvM3U8Pattern matches a full m3u8 URL (with any query string) out of a
// decoded blob. The indianservers host is tokenized
// (…/secure/<token>/<start>/<end>/<tag>/index.m3u8) but the .m3u8 anchor is
// constant, so a single pattern covers it.
var ppvM3U8Pattern = regexp.MustCompile(`https?://[^\s"'<>)\\]+?\.m3u8(?:\?[^\s"'<>)\\]*)?`)

// PpvFetch is one resolved stream: the playable URL plus the exact headers the
// browser sent with it, which the proxy must replay (the indianservers host
// 403s a bare request).
type PpvFetch struct {
	M3U8    string
	Headers http.Header
	// EmbedHost is the <embed-host> the URL was resolved through
	// (Origin/Referer are derived from it).
	EmbedHost string
	// Tag is the source tag the reply carries (e.g. "tsn5") — useful as a
	// sanity check that the decode matched the event.
	Tag string
	// Raw is the undecoded /fetch reply, retained on failure for calibration.
	Raw []byte
}

// PpvDecodeError is returned when the /fetch reply could not be turned into a
// m3u8 URL yet. It keeps the raw reply so a reachable-host run can print it
// next to a known-good URL and the keystream can be pinned.
type PpvDecodeError struct {
	URI      string
	Host     string
	Raw      []byte
	Why      string
	Attempts []string
}

func (e *PpvDecodeError) Error() string {
	return fmt.Sprintf("ppv /fetch decode: %s for %s on %s (%d bytes, %d attempts): %s",
		e.Why, e.URI, e.Host, len(e.Raw), len(e.Attempts), strings.Join(e.Attempts, "; "))
}

// resolvePpvM3U8 performs the full embed resolution for one uri_name: POST to
// <embedHost>/fetch and decode the reply to a playable m3u8. cid is the
// per-session "indians"/x-cid token (a 32-byte hex; see generatePpvCID).
func resolvePpvM3U8(ctx context.Context, client *http.Client, embedHost, uriName, cid string) (*PpvFetch, error) {
	if embedHost == "" {
		embedHost = "taifood-blog.asia"
	}
	fetchURL := "https://" + embedHost + "/fetch"
	embedBase := "https://" + embedHost
	referer := embedBase + "/embed/" + uriName
	body := []byte(ppvFetchBodyPrefix + uriName)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fetchURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Origin", embedBase)
	req.Header.Set("Referer", referer)
	req.Header.Set("Indians", cid)
	req.Header.Set("User-Agent", ppvUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ppv /fetch POST %s: %w", fetchURL, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("reading /fetch body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &PpvDecodeError{URI: uriName, Host: embedHost, Raw: raw, Why: fmt.Sprintf("status %d", resp.StatusCode)}
	}

	fetch, err := decodePpvFetch(embedHost, uriName, raw)
	if err != nil {
		dec, ok := err.(*PpvDecodeError)
		if ok {
			return nil, dec
		}
		return nil, &PpvDecodeError{URI: uriName, Host: embedHost, Raw: raw, Why: err.Error()}
	}
	return fetch, nil
}

// decodePpvFetch turns a raw /fetch reply into a PpvFetch. It first splits the
// protobuf-style framing (field 1 = the obfuscated payload, field 2 = the
// source tag), then tries each decode strategy in turn, returning the first
// that yields a URL the .m3u8 pattern accepts.
func decodePpvFetch(embedHost, uriName string, raw []byte) (*PpvFetch, error) {
	payload, tag, err := splitPpvFetchFrame(raw)
	if err != nil {
		return nil, &PpvDecodeError{URI: uriName, Host: embedHost, Raw: raw, Why: "frame split: " + err.Error()}
	}

	var attempts []string
	// Each strategy returns (decoded bytes, description).
	strategies := []func() ([]byte, string){
		func() ([]byte, string) { return payload, "raw payload" },
		func() ([]byte, string) {
			// safeXOR only errors on an empty key, which can't happen here.
			out, _ := safeXOR(payload, ppvDecodeXorKey)
			return out, "xor/known-key"
		},
		func() ([]byte, string) { return xorAllOffsets(payload, ppvDecodeXorKey), "xor/known-key@all-offsets" },
		func() ([]byte, string) { return base64First(payload), "base64" },
	}

	for _, s := range strategies {
		decoded, label := s()
		if m := ppvExtractM3U8(string(decoded)); m != "" {
			fetch := &PpvFetch{M3U8: m, EmbedHost: embedHost, Tag: tag}
			fetch.Headers = ppvSourceHeaders(embedHost)
			return fetch, nil
		}
		attempts = append(attempts, label)
	}

	// Also try to read the URL out of a JSON config some replies carry.
	if m, ok := m3u8FromJSON(payload); ok {
		fetch := &PpvFetch{M3U8: m, EmbedHost: embedHost, Tag: tag}
		fetch.Headers = ppvSourceHeaders(embedHost)
		return fetch, nil
	}

	return nil, &PpvDecodeError{
		URI:      uriName,
		Host:     embedHost,
		Raw:      raw,
		Why:      "no strategy yielded a .m3u8 URL — needs live calibration",
		Attempts: attempts,
	}
}

// splitPpvFetchFrame parses the length-delimited framing observed in the
// captured reply: 0a <varint> <payload> … 12 04 74736e35 — field 1 (the main
// payload) followed by field 2, a 4-byte source tag. It's tolerant: if the
// framing isn't present it returns the whole body as the payload with an
// empty tag.
func splitPpvFetchFrame(raw []byte) (payload []byte, tag string, err error) {
	i := 0
	var fields [][]byte
	for i < len(raw) {
		if i+1 > len(raw) {
			break
		}
		tagByte := raw[i]
		i++
		fieldNum := tagByte >> 3
		wire := tagByte & 0x7
		switch wire {
		case 0: // varint
			_, n := readVarint(raw, i)
			i += n
			fields = append(fields, []byte{byte(fieldNum)})
		case 1: // 64-bit
			fields = append(fields, raw[i:i+8])
			i += 8
		case 5: // 32-bit
			fields = append(fields, raw[i:i+4])
			i += 4
		case 2: // length-delimited
			length, n := readVarint(raw, i)
			i += n
			if length < 0 || i+int(length) > len(raw) {
				// Malformed framing; fall back to "everything is payload".
				return raw, "", nil
			}
			fields = append(fields, raw[i:i+int(length)])
			i += int(length)
		default:
			return raw, "", nil
		}
	}
	if len(fields) == 0 {
		return raw, "", nil
	}
	// The largest field is the payload; a trailing 4-ascii-byte field is the tag.
	mainIdx := 0
	var mainLen int
	for idx, f := range fields {
		if len(f) > mainLen {
			mainLen = len(f)
			mainIdx = idx
		}
	}
	payload = fields[mainIdx]
	if len(fields) > 1 {
		// Prefer a field whose bytes are all printable ASCII for the tag.
		for idx, f := range fields {
			if idx == mainIdx {
				continue
			}
			if allPrintableASCII(f) && len(f) > 0 && len(f) < 64 {
				tag = string(f)
			}
		}
	}
	return payload, tag, nil
}

// ppvSourceHeaders builds the exact headers the browser sent to the
// indianservers host (RECON.md §2): Origin + Referer from the embed host, a
// browser UA. The proxy replays these so the tokenized URL isn't 403'd.
func ppvSourceHeaders(embedHost string) http.Header {
	base := "https://" + embedHost
	h := http.Header{}
	h.Set("Origin", base)
	h.Set("Referer", base+"/")
	h.Set("User-Agent", ppvUserAgent)
	return h
}

// ppvExtractM3U8 returns the first .m3u8 URL in s, or "". It's ppv's own copy
// of scraper.go's extractM3U8: ppv decodes a raw binary buffer (not a JS
// string), so it doesn't unescape and its pattern accepts http:// as well as
// https://.
func ppvExtractM3U8(s string) string {
	m := ppvM3U8Pattern.FindString(s)
	// Trim a trailing quote/paren/backslash the regex might have missed.
	return strings.TrimRight(m, "\"')\\")
}

// m3u8FromJSON tries to read a URL out of a JW-style source config
// ({ "sources": [{ "file": "...m3u8" }] } or { "file": "..." }).
func m3u8FromJSON(b []byte) (string, bool) {
	var obj struct {
		File    string `json:"file"`
		Sources []struct {
			File string `json:"file"`
		} `json:"sources"`
	}
	if json.Unmarshal(b, &obj) != nil {
		return "", false
	}
	if u := obj.File; u != "" {
		if m := ppvExtractM3U8(u); m != "" {
			return m, true
		}
	}
	for _, s := range obj.Sources {
		if m := ppvExtractM3U8(s.File); m != "" {
			return m, true
		}
	}
	return "", false
}

// safeXOR XORs b with a repeating key (key may be shorter or longer than b).
func safeXOR(b []byte, key string) ([]byte, error) {
	if key == "" {
		return nil, fmt.Errorf("empty key")
	}
	ks := []byte(key)
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = c ^ ks[i%len(ks)]
	}
	return out, nil
}

// xorAllOffsets returns the XOR of b with key at the offset that produces the
// most printable-ASCII output — a cheap heuristic that, for a short repeating
// key, tends to land on a readable alignment even if we don't know the phase.
func xorAllOffsets(b []byte, key string) []byte {
	ks := []byte(key)
	if len(ks) == 0 {
		return b
	}
	best := b
	bestScore := -1
	for off := 0; off < len(ks); off++ {
		out := make([]byte, len(b))
		for i, c := range b {
			out[i] = c ^ ks[(i+off)%len(ks)]
		}
		score := printableRun(out)
		if score > bestScore {
			bestScore = score
			best = out
		}
	}
	return best
}

// base64First tries to base64-decode b (trying all three padding/offset
// variants) and returns the first that decodes cleanly, else b.
func base64First(b []byte) []byte {
	s := string(b)
	for i := 0; i < len(s) && i < 3; i++ {
		sub := s[i:]
		if out, err := decodeBase64Flexible(sub); err == nil && len(out) > 0 {
			return out
		}
	}
	return b
}

// decodeBase64Flexible base64-decodes s trying RawStd, Std, URL and RawURL
// alphabets (padding is added as needed), returning the first that succeeds.
func decodeBase64Flexible(s string) ([]byte, error) {
	pad := func(x string) string {
		if mod := len(x) % 4; mod != 0 {
			x += strings.Repeat("=", 4-mod)
		}
		return x
	}
	decoders := []func(string) ([]byte, error){
		func(x string) ([]byte, error) { return base64.RawStdEncoding.DecodeString(x) },
		func(x string) ([]byte, error) { return base64.StdEncoding.DecodeString(pad(x)) },
		func(x string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(x) },
		func(x string) ([]byte, error) { return base64.URLEncoding.DecodeString(pad(x)) },
	}
	var lastErr error
	for _, d := range decoders {
		if out, err := d(s); err == nil {
			return out, nil
		} else {
			lastErr = err
		}
	}
	return nil, lastErr
}

// readVarint decodes a base-128 varint starting at b[off]; it returns the
// value and the number of bytes consumed. On a truncated or runaway varint it
// returns what it could read and stops at the end of b.
func readVarint(b []byte, off int) (int64, int) {
	var value int64
	var shift uint
	start := off
	for off < len(b) {
		c := b[off]
		off++
		value |= int64(c&0x7f) << shift
		if c&0x80 == 0 {
			break
		}
		shift += 7
		if shift >= 64 {
			break
		}
	}
	return value, off - start
}

// generatePpvCID returns a fresh 32-byte hex "indians"/x-cid token. The token
// is per-session; a random value is the least-wrong default until a live run
// confirms whether the server requires a specific one (see RECON.md §2).
func generatePpvCID() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// Fall back to a time-seeded value; still 32 bytes of hex.
		for i := range buf {
			buf[i] = byte(time.Now().UnixNano() >> (uint(i) % 7))
		}
	}
	return hex.EncodeToString(buf)
}

func allPrintableASCII(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// printableRun scores how many runs of printable ASCII b contains — higher is
// more likely to be a readable decode.
func printableRun(b []byte) int {
	score, run := 0, 0
	for _, c := range b {
		if c >= 0x20 && c < 0x7f {
			run++
			score += run
		} else {
			run = 0
		}
	}
	return score
}

// CALIBRATION
//
// To pin the exact decode once a host that can reach the embed network is
// available (RECON.md §3), run `cabrito-server ppv-probe <uri_name>` there and
// compare the PpvDecodeError.Raw (hex-dumped) against the m3u8 the browser
// actually played (from a fresh HAR's "indianservers … index.m3u8" request).
// With (reply, known-URL) in hand, the XOR keystream and any non-XOR layer are
// recoverable; feed it into safeXOR/xorAllOffsets or add a strategy here.
