package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	os.Setenv("MOCKAPI_DATABASE_URL", "postgres://localhost:5432/emma_test")
	os.Setenv("MOCKAPI_DATABASE_USERNAME", "emma")
	os.Setenv("MOCKAPI_DATABASE_PASSWORD", "secret")
	defer os.Unsetenv("MOCKAPI_DATABASE_URL")
	defer os.Unsetenv("MOCKAPI_DATABASE_USERNAME")
	defer os.Unsetenv("MOCKAPI_DATABASE_PASSWORD")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.BindAddr != "127.0.0.1:8080" {
		t.Errorf("BindAddr = %q, want 127.0.0.1:8080", cfg.BindAddr)
	}
	if cfg.LookupMode != "immediate" {
		t.Errorf("LookupMode = %q, want immediate", cfg.LookupMode)
	}
	if cfg.DatabaseUsername != "emma" {
		t.Errorf("DatabaseUsername = %q, want emma", cfg.DatabaseUsername)
	}
	if cfg.DatabasePassword != "secret" {
		t.Errorf("DatabasePassword = %q, want secret", cfg.DatabasePassword)
	}
	if cfg.MaxMatchBodyBytes != 1048576 {
		t.Errorf("MaxMatchBodyBytes = %d, want 1048576", cfg.MaxMatchBodyBytes)
	}
	if cfg.MaxBulkRoutes != 500 {
		t.Errorf("MaxBulkRoutes = %d, want 500", cfg.MaxBulkRoutes)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	os.Unsetenv("MOCKAPI_DATABASE_URL")
	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing DATABASE_URL")
	}
}

func TestLoadCachedModeRequiresTTL(t *testing.T) {
	os.Setenv("MOCKAPI_DATABASE_URL", "postgres://localhost:5432/emma_test")
	os.Setenv("MOCKAPI_LOOKUP_MODE", "cached")
	os.Unsetenv("MOCKAPI_CACHE_TTL")
	defer func() {
		os.Unsetenv("MOCKAPI_DATABASE_URL")
		os.Unsetenv("MOCKAPI_LOOKUP_MODE")
	}()

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for cached mode without TTL")
	}
}

func TestLoadCachedModeWithTTL(t *testing.T) {
	os.Setenv("MOCKAPI_DATABASE_URL", "postgres://localhost:5432/emma_test")
	os.Setenv("MOCKAPI_LOOKUP_MODE", "cached")
	os.Setenv("MOCKAPI_CACHE_TTL", "30s")
	defer func() {
		os.Unsetenv("MOCKAPI_DATABASE_URL")
		os.Unsetenv("MOCKAPI_LOOKUP_MODE")
		os.Unsetenv("MOCKAPI_CACHE_TTL")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.CacheTTL.Seconds() != 30 {
		t.Errorf("CacheTTL = %v, want 30s", cfg.CacheTTL)
	}
}

func TestLoadInvalidLookupMode(t *testing.T) {
	os.Setenv("MOCKAPI_DATABASE_URL", "postgres://localhost:5432/emma_test")
	os.Setenv("MOCKAPI_LOOKUP_MODE", "invalid")
	defer func() {
		os.Unsetenv("MOCKAPI_DATABASE_URL")
		os.Unsetenv("MOCKAPI_LOOKUP_MODE")
	}()

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for invalid lookup mode")
	}
}
