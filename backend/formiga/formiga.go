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

	log.Printf("Formiga is running on %s", cfg.FormigaGrpcAddr)

	if err := grpcServer.Serve(listener); err != nil {
		log.Fatal(err)
	}

	log.Println("Formiga service terminated")
}
