package formiga

// ppv_resolve.go
//
// On-demand ppv resolution for the proxy. When a viewer starts a ppv stream, the
// proxy asks formiga — which owns the headless-browser helper and its env
// (PPV_HELPER/PPV_NODE/PPV_CHROME) — for a fresh, signed m3u8 instead of
// playing the stored one. The stored URL's indianservers.st token is time-boxed
// and can go stale between the 3h ingests, so a stale ppv source is re-resolved
// at play time rather than marked down.
//
// The endpoint is HTTP, not gRPC: the Formiga gRPC service can't be regenerated
// without protoc/buf (neither is installed), and hand-rolling the proto message
// code is error-prone. formiga's Run hosts this on a loopback HTTP listener; the
// proxy dials it (see api/formiga). See tmp/ppv/DESIGN.md.

import (
	"cabrito/types"
	"context"
	"encoding/json"
	"log"
	"net/http"
)

// resolvePpv drives the headless-browser helper for one event and returns a
// fresh m3u8 plus the exact headers to replay it. It does NOT verify the URL
// plays: the proxy verifies on its own fetch and re-resolves on failure, which
// keeps this the fast path (a single browser resolve, no extra round-trip).
func resolvePpv(ctx context.Context, uriName, embedHost string) (*types.PpvResolveResponse, error) {
	fetch, err := resolvePpvM3U8Browser(ctx, embedHost, uriName, generatePpvCID())
	if err != nil {
		return nil, err
	}

	return &types.PpvResolveResponse{
		M3U8:    fetch.M3U8,
		Host:    fetch.EmbedHost,
		Tag:     fetch.Tag,
		Headers: flattenPpvHeaders(fetch.Headers),
	}, nil
}

// flattenPpvHeaders turns the http.Header into the single-valued map the
// PpvResolveResponse carries. Every ppv header (Origin/Referer/UA, possibly a
// token) is single-valued, so the first value wins.
func flattenPpvHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vs := range h {
		if len(vs) > 0 {
			out[k] = vs[0]
		}
	}
	return out
}

// resolveMux builds the loopback HTTP mux formiga's Run hosts for the on-demand
// ppv resolver.
func resolveMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /resolve", ServePpvResolve)
	return mux
}

// ServePpvResolve handles POST /resolve: it decodes a PpvResolveRequest, resolves
// a fresh m3u8 via the browser helper, and writes the PpvResolveResponse. It's
// the resolver endpoint formiga's Run hosts so the proxy can re-resolve a ppv
// source on demand without driving a browser itself.
func ServePpvResolve(w http.ResponseWriter, r *http.Request) {
	var req types.PpvResolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.UriName == "" {
		http.Error(w, "uriName is required", http.StatusBadRequest)
		return
	}

	resp, err := resolvePpv(r.Context(), req.UriName, req.EmbedHost)
	if err != nil {
		if _, notConfigured := err.(PpvBrowserNotConfigured); notConfigured {
			// The helper isn't wired up on this host; the proxy falls back to
			// the stored URL, so this is a soft "unavailable", not an error.
			log.Printf("ppv resolve %s: %v", req.UriName, err)
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		log.Printf("ppv resolve %s: %v", req.UriName, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
