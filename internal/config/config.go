// Package config provides environment-based configuration for the EMMA MockAPI service.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all service configuration values.
type Config struct {
	BindAddr          string
	DatabaseURL       string
	DatabaseUsername  string
	DatabasePassword  string
	LookupMode        string // "immediate" or "cached"
	CacheTTL          time.Duration
	MaxMatchBodyBytes int64
	MaxBulkRoutes     int
	LogRequestHeaders bool
	MaxLogBodyBytes   int64
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (*Config, error) {
	cfg := &Config{
		BindAddr:          envOr("MOCKAPI_BIND_ADDR", "127.0.0.1:8080"),
		DatabaseURL:       os.Getenv("MOCKAPI_DATABASE_URL"),
		DatabaseUsername:  os.Getenv("MOCKAPI_DATABASE_USERNAME"),
		DatabasePassword:  os.Getenv("MOCKAPI_DATABASE_PASSWORD"),
		LookupMode:        envOr("MOCKAPI_LOOKUP_MODE", "immediate"),
		LogRequestHeaders: envOrBool("MOCKAPI_LOG_REQUEST_HEADERS", true),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("MOCKAPI_DATABASE_URL is required")
	}

	if cfg.LookupMode != "immediate" && cfg.LookupMode != "cached" {
		return nil, fmt.Errorf("MOCKAPI_LOOKUP_MODE must be 'immediate' or 'cached', got %q", cfg.LookupMode)
	}

	if cfg.LookupMode == "cached" {
		ttl := os.Getenv("MOCKAPI_CACHE_TTL")
		if ttl == "" {
			return nil, fmt.Errorf("MOCKAPI_CACHE_TTL is required when MOCKAPI_LOOKUP_MODE=cached")
		}
		d, err := time.ParseDuration(ttl)
		if err != nil {
			return nil, fmt.Errorf("invalid MOCKAPI_CACHE_TTL %q: %w", ttl, err)
		}
		cfg.CacheTTL = d
	}

	maxBody, err := envOrInt64("MOCKAPI_MAX_MATCH_BODY_BYTES", 1048576)
	if err != nil {
		return nil, err
	}
	cfg.MaxMatchBodyBytes = maxBody

	maxBulk, err := envOrInt("MOCKAPI_MAX_BULK_ROUTES", 500)
	if err != nil {
		return nil, err
	}
	cfg.MaxBulkRoutes = maxBulk

	maxLogBody, err := envOrInt64("MOCKAPI_MAX_LOG_BODY_BYTES", 1048576)
	if err != nil {
		return nil, err
	}
	cfg.MaxLogBodyBytes = maxLogBody

	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envOrBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envOrInt64(key string, fallback int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, v, err)
	}
	return n, nil
}

func envOrInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, v, err)
	}
	return n, nil
}
