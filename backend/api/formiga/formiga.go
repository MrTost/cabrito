// Package formiga is cabrito's HTTP-facing client for the formiga service:
// it dials formiga over gRPC and translates calls into the JSON/SSE API the
// admin UI consumes, so the browser never needs to know gRPC exists.
package formiga

import (
	"bytes"
	"cabrito/config"
	pb "cabrito/formiga/rpc"
	"cabrito/types"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Api struct {
	client pb.FormigaClient

	// resolveAddr is where formiga's on-demand ppv resolver (HTTP POST /resolve)
	// listens; see ResolvePpv. Empty disables ppv re-resolution on the proxy.
	resolveAddr string
}

func Create() *Api {
	cfg := config.GetConfig()

	// grpc.NewClient connects lazily: formiga doesn't need to be up yet, and
	// requests just fail (translated to a 5xx below) until it is.
	conn, err := grpc.NewClient(cfg.FormigaGrpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to create formiga client: %v", err)
	}

	return &Api{
		client:      pb.NewFormigaClient(conn),
		resolveAddr: cfg.FormigaResolveAddr,
	}
}

// ResolvePpv asks formiga to resolve a fresh, signed ppv m3u8 for a ppv event —
// the on-demand re-resolution the proxy does at play time so a stale stored
// indianservers.st token is refreshed instead of played. It's an HTTP call to
// formiga's resolver endpoint (see formiga/ppv_resolve.go): the Formiga gRPC
// service can't carry this RPC without protoc, so it's HTTP instead.
//
// A non-200 (formiga down, helper unconfigured, or a resolve failure) returns an
// error so the caller falls back to the stored URL rather than failing the play.
func (api *Api) ResolvePpv(ctx context.Context, req types.PpvResolveRequest) (*types.PpvResolveResponse, error) {
	if api.resolveAddr == "" {
		return nil, fmt.Errorf("ppv resolver: formiga resolve addr not configured")
	}

	url := "http://" + api.resolveAddr + "/resolve"
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("ppv resolver: encoding request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ppv resolver: building request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// A browser resolve can take a few seconds; give it room but don't hang the
	// play indefinitely.
	httpClient := &http.Client{Timeout: 60 * time.Second}
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ppv resolver: calling formiga: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ppv resolver: formiga returned %d", resp.StatusCode)
	}

	var out types.PpvResolveResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("ppv resolver: decoding response: %w", err)
	}
	if out.M3U8 == "" {
		return nil, fmt.Errorf("ppv resolver: empty m3u8 in response")
	}
	return &out, nil
}
