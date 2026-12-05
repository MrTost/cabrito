package live_stream

// ppv-resolve.go
//
// On-demand ppv re-resolution on the play path. A ppv source's stored
// indianservers.st m3u8 carries a time-boxed, unforgeable token that can go
// stale between the 3h ingests, so when a viewer starts a ppv stream the proxy
// re-resolves a fresh m3u8 (via the PpvResolver, which dials formiga's HTTP
// resolver) instead of playing the stored one — and only falls back to the
// stored URL if the resolver is unavailable or fails. This is the "launch the
// browser on click, send the fresh playlist to the player" behavior.

import (
	"cabrito/types"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// ppvResolveTTL is how long a freshly resolved ppv m3u8 is trusted before the
// next master request re-resolves it. Short enough that a short-lived token is
// refreshed before it can expire; the stored URL is always the fallback, so a
// stale cache entry can at worst waste one fetch.
const ppvResolveTTL = 2 * time.Minute

// ppvChannelPrefix is the canonical ppv event page the catalog stores as a
// source's ChannelUrl; the uri_name (the thing to resolve) is what follows it.
const ppvChannelPrefix = "https://ppv.st/live/"

// ppvCacheKey is the cache key for a source's freshly resolved m3u8.
func ppvCacheKey(sourceId string) string { return "ppv-resolve/" + sourceId }

// resolvePpvSource re-resolves a fresh ppv m3u8 on demand and returns a copy of
// the source with the fresh URL + headers. It's cache-aware (a recent resolve is
// reused for the token window) and, on any failure, returns ok=false so the
// caller uses the stored URL. A non-ppv source, or a disabled resolver, is
// returned unchanged with ok=false.
func (api *LiveStreamApi) resolvePpvSource(ctx context.Context, source types.LiveStreamSource) (types.LiveStreamSource, bool) {
	if api.ppv == nil || source.ProviderId != "ppv" {
		return source, false
	}

	// Recover the resolve inputs from the stored source: the uri_name is the
	// tail of ChannelUrl (https://ppv.st/live/<uri_name>); the embed host is the
	// Origin header the resolver recorded.
	uriName := strings.TrimPrefix(source.ChannelUrl, ppvChannelPrefix)
	if uriName == "" || uriName == source.ChannelUrl {
		log.Printf("ppv resolve: %s: no uri_name in ChannelUrl %q, using stored URL", source.SourceId, source.ChannelUrl)
		return source, false
	}
	embedHost := strings.TrimPrefix(source.SourceHeaders.Get("Origin"), "https://")

	// A recently resolved m3u8 is reused; the token lives well past the TTL for
	// the channels we've seen, so this is the common (fast) path.
	if cached, found := api.cache.Get(ppvCacheKey(source.SourceId)); found {
		var resp types.PpvResolveResponse
		if json.Unmarshal(cached, &resp) == nil && resp.M3U8 != "" {
			applyResolvedPpv(&source, resp.M3U8, resp.Headers)
			return source, true
		}
	}

	resp, err := api.ppv.ResolvePpv(ctx, types.PpvResolveRequest{UriName: uriName, EmbedHost: embedHost})
	if err != nil {
		// formiga down, helper unconfigured, or a resolve failure: the stored
		// URL may still play, so fall back rather than fail the play.
		log.Printf("ppv resolve: %s: re-resolve failed, using stored URL: %v", source.SourceId, err)
		return source, false
	}

	applyResolvedPpv(&source, resp.M3U8, resp.Headers)
	if b, e := json.Marshal(resp); e == nil {
		api.cache.Set(ppvCacheKey(source.SourceId), b, ppvResolveTTL)
	}
	log.Printf("ppv resolve: %s: fresh m3u8 from formiga via %s", source.SourceId, resp.Host)
	return source, true
}

// applyResolvedPpv points a source at a freshly resolved m3u8, splitting it into
// the SourceUrl/SourceFile/SourceQuery the proxy's URL builder expects (mirroring
// formiga's applyPpvSourceUrl — the token lives in the path, so path segments
// must be kept), and swapping in the resolver's headers.
func applyResolvedPpv(source *types.LiveStreamSource, m3u8 string, headers map[string]string) {
	parsed, err := url.Parse(m3u8)
	if err != nil {
		// Keep the raw URL so a parse hiccup doesn't lose the source.
		source.SourceUrl = m3u8
		source.SourceFile = ""
		source.SourceQuery = nil
		return
	}
	source.SourceUrl = parsed.Scheme + "://" + parsed.Host + path.Dir(parsed.Path) + "/"
	source.SourceFile = path.Base(parsed.Path)
	source.SourceQuery = parsed.Query()

	if len(headers) > 0 {
		h := http.Header{}
		for k, v := range headers {
			if v != "" {
				h.Set(k, v)
			}
		}
		source.SourceHeaders = h
	}
}
