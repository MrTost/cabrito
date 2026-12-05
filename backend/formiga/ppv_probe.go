package formiga

// ppv_probe.go
//
// RunPpvProbe is a standalone diagnostic for calibrating the ppv.m3u8 decode
// (see ppv_resolver.go CALIBRATION notes). It has no DB dependency, so it can
// run anywhere that can reach the embed network — which is exactly where it's
// useful, since that network is unreachable from the dev box.
//
//   cabrito-server ppv-probe                       # list current live items
//   cabrito-server ppv-probe <uri_name>            # resolve one via pure-Go /fetch decode
//   cabrito-server ppv-probe <uri_name> --browser  # resolve via the headless-browser helper
//   cabrito-server ppv-probe <uri_name> --verify   # also checkStream the m3u8
//   cabrito-server ppv-probe <uri_name> --cid=<hex>  # pin the x-cid/indians token
//   cabrito-server ppv-probe <uri_name> --insecure # skip TLS verify (embed host cert)
//
// --browser is the production path (needs PPV_HELPER + node + Chrome). The pure-Go
// decode is the fallback/diagnostic: the printed raw reply (hex) next to the m3u8
// the browser actually played (from a fresh HAR) is what would pin the XOR
// keystream so resolvePpvM3U8 could be completed — but the decode was found to be
// infeasible in pure Go (see tmp/ppv/RECON.md §7), so --browser is the real path.

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func RunPpvProbe(args []string) error {
	uriName := ""
	verify := false
	cid := ""
	insecure := false
	browser := false
	for _, a := range args {
		switch {
		case a == "--verify":
			verify = true
		case a == "--browser":
			// Use the headless-browser helper (ppv_browser.go) — the production
			// path — instead of the pure-Go /fetch decoder. Needs PPV_HELPER set.
			browser = true
		case a == "--insecure":
			// DIAGNOSTIC ONLY: the embed host (taifood-blog.asia and kin)
			// presents a non-standards-compliant TLS cert, so a calibration run
			// that needs to capture the raw /fetch reply can skip verification.
			// This flag exists only in the probe, never in the task — the task's
			// client keeps default verification.
			insecure = true
		case strings.HasPrefix(a, "--cid="):
			cid = strings.TrimPrefix(a, "--cid=")
		case a != "" && !strings.HasPrefix(a, "-"):
			uriName = a
		}
	}

	client := &http.Client{Timeout: 30 * time.Second}
	if insecure {
		client.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}
	}

	// Fetch the live-now list the same way the task does, but with the known
	// ppv.st config (no DB row needed for a diagnostic).
	listBody, err := fetchPpvListURL(client, "https://api.ppv.st", ppvUserAgent)
	if err != nil {
		return fmt.Errorf("fetching live-now list: %w", err)
	}
	live, err := parseLiveEvents(listBody)
	if err != nil {
		return fmt.Errorf("parsing live-now list: %w", err)
	}

	fmt.Printf("=== ppv live-now: %d items ===\n", len(live))
	for i := range live {
		ev := live[i]
		marker := "  "
		if ev.URIName == uriName {
			marker = ">> "
		}
		fmt.Printf("%s%s  %-45s  embed=%s  sub=%d  %s\n",
			marker, ev.Name, trunc(ev.URIName, 45), embedHostOnly(ev.Iframe), len(ev.Substreams), liveWindow(ev))
	}

	if uriName == "" {
		fmt.Println("\n(no uri_name given — pass one to resolve it)")
		return nil
	}

	ev, ok := findEvent(live, uriName)
	if !ok {
		return fmt.Errorf("uri_name %q not found in the live list", uriName)
	}
	if cid == "" {
		cid = generatePpvCID()
	}

	embedHost := ppvEmbedHost(ev.Iframe)
	if browser {
		fmt.Printf("\n=== resolving %s via %s (headless-browser helper) ===\n", uriName, embedHost)
	} else {
		fmt.Printf("\n=== resolving %s via %s (pure-Go /fetch decode) ===\n", uriName, embedHost)
	}
	var fetch *PpvFetch
	if browser {
		// The production path: load the embed in a real browser and intercept the
		// indianservers m3u8 XHR. Needs PPV_HELPER (+ node + Chrome) on this host.
		fetch, err = resolvePpvM3U8Browser(context.Background(), embedHost, uriName, cid)
	} else {
		fetch, err = resolvePpvM3U8(context.Background(), client, embedHost, uriName, cid)
	}
	if err != nil {
		if dec, ok := err.(*PpvDecodeError); ok {
			fmt.Printf("DECODE NOT READY: %s\n", dec.Why)
			fmt.Printf("uri=%s host=%s\n", dec.URI, dec.Host)
			fmt.Printf("attempts tried: %s\n", strings.Join(dec.Attempts, ", "))
			fmt.Printf("raw reply (%d bytes):\n  %s\n", len(dec.Raw), hex.EncodeToString(dec.Raw))
			return fmt.Errorf("decode not ready (paste this raw + the browser's m3u8 to finish it)")
		}
		return err
	}

	fmt.Printf("RESOLVED m3u8: %s\n", fetch.M3U8)
	fmt.Printf("tag=%s  embedHost=%s\n", fetch.Tag, fetch.EmbedHost)
	fmt.Printf("headers:\n")
	for k, vs := range fetch.Headers {
		for _, v := range vs {
			fmt.Printf("  %s: %s\n", k, v)
		}
	}

	if verify {
		check := checkStream(context.Background(), client, fetch.M3U8, func(req *http.Request) {
			applyPpvSourceHeaders(req, fetch.Headers)
		})
		fmt.Printf("verify: OK=%v resolution=%s latency=%dms\n", check.OK, check.Resolution, check.LatencyMs)
	}
	return nil
}

// fetchPpvListURL is the DB-free list fetch the probe uses; the task's
// fetchPpvList wraps it with a scrape_site's config.
func fetchPpvListURL(client *http.Client, base, userAgent string) ([]byte, error) {
	listURL := fmt.Sprintf("%s/api/streams", strings.TrimRight(base, "/"))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Origin", "https://ppv.st")
	req.Header.Set("Referer", "https://ppv.st/")
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func parseLiveEvents(body []byte) ([]ppvEvent, error) {
	var resp ppvAPIResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	return collectLiveEvents(resp, time.Now().Unix()), nil
}

func findEvent(events []ppvEvent, uriName string) (ppvEvent, bool) {
	for i := range events {
		if events[i].URIName == uriName {
			return events[i], true
		}
	}
	return ppvEvent{}, false
}

func embedHostOnly(iframe string) string {
	if strings.Contains(iframe, "://") {
		rest := iframe[strings.Index(iframe, "://")+3:]
		if s := strings.IndexByte(rest, '/'); s >= 0 {
			return rest[:s]
		}
		return rest
	}
	return "-"
}

func liveWindow(ev ppvEvent) string {
	if ev.isAlwaysLive() {
		return "24/7"
	}
	if ev.StartsAt == 0 && ev.EndsAt == 0 {
		return "no-window"
	}
	return fmt.Sprintf("%s→%s", time.Unix(ev.StartsAt, 0).UTC().Format("15:04"), time.Unix(ev.EndsAt, 0).UTC().Format("15:04"))
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
