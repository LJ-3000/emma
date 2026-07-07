// Command emma starts the EMMA MockAPI service.
package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/LJ-3000/emma/internal/cache"
	"github.com/LJ-3000/emma/internal/config"
	"github.com/LJ-3000/emma/internal/handler"
	"github.com/LJ-3000/emma/internal/postgres"
)

func main() {
	//hardcode credentials for now
	cfg := &config.Config{
		BindAddr:          ":80",
		DatabaseURL:       "postgres://agentforceone.cyrssoeoo8qd.us-east-1.rds.amazonaws.com:5432/postgres?sslmode=require",
		DatabaseUsername:  "postgres",
		DatabasePassword:  "postgres",
		LookupMode:        "immediate",
		MaxMatchBodyBytes: 1048576,
		MaxBulkRoutes:     500,
		LogRequestHeaders: true,
		MaxLogBodyBytes:   1048576,
	}

	repo, err := postgres.New(cfg.DatabaseURL, cfg.DatabaseUsername, cfg.DatabasePassword)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer repo.Close()

	var cached *cache.CachedRepository
	if cfg.LookupMode == "cached" {
		cached = cache.NewCached(repo, cfg.CacheTTL)
	}

	h := handler.New(repo, cached, cfg)
	router := h.Router()

	log.Printf("EMMA MockAPI starting on %s (lookup_mode=%s)", cfg.BindAddr, cfg.LookupMode)
	fmt.Printf("Management API: http://%s/_mockapi/routes\n", cfg.BindAddr)
	fmt.Printf("Public mock:    http://%s/\n", cfg.BindAddr)

	if err := http.ListenAndServe(cfg.BindAddr, router); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
