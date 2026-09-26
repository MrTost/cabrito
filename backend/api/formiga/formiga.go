// Package formiga is cabrito's HTTP-facing client for the formiga service:
// it dials formiga over gRPC and translates calls into the JSON/SSE API the
// admin UI consumes, so the browser never needs to know gRPC exists.
package formiga

import (
	"cabrito/config"
	pb "cabrito/rpc/formiga"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Api struct {
	client pb.FormigaClient
}

func Create() *Api {
	cfg := config.GetConfig()

	// grpc.NewClient connects lazily: formiga doesn't need to be up yet, and
	// requests just fail (translated to a 5xx below) until it is.
	conn, err := grpc.NewClient(cfg.FormigaGrpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to create formiga client: %v", err)
	}

	return &Api{client: pb.NewFormigaClient(conn)}
}
