package formiga

// ppv_browser.go
//
// The ppv m3u8 lives behind a packed JS+WASM obfuscator whose signed, time-boxed
// token only the embed's own runtime can produce (see tmp/ppv/RECON.md §7). We
// therefore resolve it by driving a real browser: ppv-helper/resolve.js loads the
// embed page and intercepts the *.indianservers.st/**/index.m3u8 XHR the page
// makes, returning the URL plus the exact headers it sent. This file execs that
// helper and adapts its JSON to the *PpvFetch the rest of the task already
// consumes, so checkStream/save are unchanged.
//
// Configuration (environment, set on the host that runs the task — it must both
// reach the embed network and have Node + a Chrome binary):
//   PPV_HELPER    path to ppv-helper/resolve.js (REQUIRED to enable this path;
//                 when unset the task logs and skips the event)
//   PPV_NODE      the node binary (default "node")
//   PPV_EMBED_HOST / PPV_CHROME / PPV_UA / PPV_TIMEOUT_MS
//                 passed through to the helper (PPV_EMBED_HOST is set per call)
//
// The pure-Go resolver in ppv_resolver.go is kept for the ppv-probe diagnostic
// but is not used by the task: its decode is infeasible without the captured
// /fetch wiring, which the browser approach sidesteps entirely.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"
)

// PpvBrowserNotConfigured is returned when PPV_HELPER is unset. The caller logs a
// clear "set PPV_HELPER" message and skips the event rather than erroring the run.
type PpvBrowserNotConfigured struct{}

func (PpvBrowserNotConfigured) Error() string {
	return "ppv browser helper not configured: set PPV_HELPER to ppv-helper/resolve.js " +
		"(and have node + a Chrome/Chromium binary on this host)"
}

// isPpvBrowserConfigured reports whether the browser resolver can run here.
func isPpvBrowserConfigured() bool { return os.Getenv("PPV_HELPER") != "" }

// ppvBrowserResult mirrors the JSON resolve.js writes to stdout.
type ppvBrowserResult struct {
	M3U8      string            `json:"m3u8"`
	Host      string            `json:"host"`
	EmbedHost string            `json:"embedHost"`
	Tag       string            `json:"tag"`
	Headers   map[string]string `json:"headers"`
}

// resolvePpvM3U8Browser runs the headless-browser helper for one uri_name and
// returns the resolved *PpvFetch (URL + replay headers). When PPV_HELPER is unset
// it returns PpvBrowserNotConfigured so the caller can skip cleanly.
func resolvePpvM3U8Browser(ctx context.Context, embedHost, uriName, cid string) (*PpvFetch, error) {
	helper := os.Getenv("PPV_HELPER")
	if helper == "" {
		return nil, PpvBrowserNotConfigured{}
	}
	node := orDefault(os.Getenv("PPV_NODE"), "node")

	// The helper launches a browser and waits for a request; give it a generous
	// but bounded window. ctx still cancels it on task stop.
	execCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(execCtx, node, helper, uriName)
	// PPV_EMBED_HOST is set per call; PPV_CHROME/PPV_UA/PPV_TIMEOUT_MS inherit from
	// the process environment.
	cmd.Env = append(os.Environ(), "PPV_EMBED_HOST="+embedHost)

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ppv browser helper: %w (output: %s)", err, string(out))
	}

	var r ppvBrowserResult
	if e := json.Unmarshal(out, &r); e != nil {
		return nil, fmt.Errorf("ppv browser helper: bad JSON %q: %w", string(out), e)
	}
	if r.M3U8 == "" {
		return nil, fmt.Errorf("ppv browser helper: empty m3u8 in result")
	}

	host := embedHost
	if r.EmbedHost != "" {
		host = r.EmbedHost
	}
	fetch := &PpvFetch{
		M3U8:      r.M3U8,
		EmbedHost: host,
		Tag:       r.Tag,
		Headers:   ppvHeadersFromMap(r.Headers),
	}
	// Fill the headers the indianservers host needs even if the browser didn't
	// send one (Origin/Referer come from the embed host; UA from the constant).
	if fetch.Headers.Get("Origin") == "" {
		fetch.Headers.Set("Origin", "https://"+host)
	}
	if fetch.Headers.Get("Referer") == "" {
		fetch.Headers.Set("Referer", "https://"+host+"/")
	}
	if fetch.Headers.Get("User-Agent") == "" {
		fetch.Headers.Set("User-Agent", ppvUserAgent)
	}
	return fetch, nil
}

// ppvHeadersFromMap turns the helper's flat header map into an http.Header. Set
// canonicalizes the names (origin→Origin, x-cid→X-Cid), which indianservers
// accepts case-insensitively. Empty values are dropped.
func ppvHeadersFromMap(m map[string]string) http.Header {
	h := http.Header{}
	for k, v := range m {
		if v == "" {
			continue
		}
		h.Set(k, v)
	}
	return h
}
