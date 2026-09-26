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
		FormigaGrpcAddr: "localhost:9090",
	}
	if err := json.Unmarshal(file, cfg); err != nil {
		log.Fatalf("Error parsing config file: %v", err)
	}
}

func GetConfig() *Config {
	configOnce.Do(initConfig)
	return cfg
}
