// Package formiga schedules and runs background tasks outside the cabrito
// proxy process, so long-running or heavy jobs never compete with cabrito
// for CPU or memory. It's driven either by its own cron scheduler or by a
// manual trigger relayed from the admin UI through cabrito's gRPC client.
package formiga

import (
	"cabrito/config"
	"cabrito/database"
	formigadb "cabrito/formiga/db"
	pb "cabrito/formiga/rpc"
	"cabrito/logstream"
	"io"
	"log"
	"net"
	"net/http"
	"os"

	"google.golang.org/grpc"
)

func Run() {
	log.SetOutput(io.MultiWriter(os.Stderr, logstream.Default))

	log.Println("Formiga service initiating")

	database.RunMigration()

	catalog, pool := database.Create()
	defer pool.Close()

	db := formigadb.Create(pool)
	manager := NewManager(db, TaskDeps{
		ScrapeSites:           db,
		SourceKeeps:           db,
		LiveSources:           catalog.LiveStreamSource,
		LiveChannels:          catalog.LiveStreamChannel,
		LiveCategories:        catalog.LiveStreamCategory,
		LiveChannelCategories: catalog.LiveStreamChannelCategory,
	})
	scheduler := NewScheduler(manager)
	scheduler.Start()

	cfg := config.GetConfig()

	listener, err := net.Listen("tcp", cfg.FormigaGrpcAddr)
	if err != nil {
		log.Fatalf("Formiga failed to listen on %s: %v", cfg.FormigaGrpcAddr, err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterFormigaServer(grpcServer, newGrpcServer(manager))

	// The on-demand ppv resolver the proxy dials at play time (see ppv_resolve.go).
	// Loopback HTTP — not gRPC, because the Formiga gRPC service can't be
	// regenerated without protoc. Started before the blocking gRPC serve below.
	resolveAddr := cfg.FormigaResolveAddr
	resolveServer := &http.Server{
		Addr:    resolveAddr,
		Handler: resolveMux(),
	}
	go func() {
		log.Printf("Formiga ppv resolver listening on %s", resolveAddr)
		if err := resolveServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Formiga ppv resolver: %v", err)
		}
	}()

	log.Printf("Formiga is running on %s", cfg.FormigaGrpcAddr)

	if err := grpcServer.Serve(listener); err != nil {
		log.Fatal(err)
	}

	log.Println("Formiga service terminated")
}
