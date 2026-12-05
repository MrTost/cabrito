package config

import (
	"encoding/json"
	"log"
	"os"
	"sync"
)

type Config struct {
	DatabaseURL string `json:"database_url"`

	// FormigaGrpcAddr is where formiga's gRPC server listens, and where
	// cabrito dials it. Loopback-only: never exposed to the internet.
	FormigaGrpcAddr string `json:"formiga_grpc_addr"`

	// FormigaResolveAddr is where formiga's on-demand ppv resolver (HTTP POST
	// /resolve) listens, and where cabrito dials it to re-resolve a ppv source's
	// m3u8 at play time. Loopback-only.
	FormigaResolveAddr string `json:"formiga_resolve_addr"`
}

var configOnce sync.Once
var cfg *Config

func initConfig() {
	file, err := os.ReadFile("config.json")
	if err != nil {
		log.Fatalf("Error reading config file: %v", err)
	}

	// Parse JSON into Config struct
	cfg = &Config{
		FormigaGrpcAddr:    "localhost:9090",
		FormigaResolveAddr: "localhost:9091",
	}
	if err := json.Unmarshal(file, cfg); err != nil {
		log.Fatalf("Error parsing config file: %v", err)
	}
}

func GetConfig() *Config {
	configOnce.Do(initConfig)
	return cfg
}
