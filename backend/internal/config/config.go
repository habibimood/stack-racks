// Package config loads server settings from environment variables.
package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	DBPath     string
	ListenAddr string
	SessionTTL time.Duration
}

// Load reads PF_* environment variables, falling back to defaults that are
// safe for local development (localhost only).
func Load() (Config, error) {
	cfg := Config{
		DBPath:     getenv("PF_DB_PATH", "./data/finance.db"),
		ListenAddr: getenv("PF_LISTEN_ADDR", "127.0.0.1:8080"),
	}

	ttl, err := time.ParseDuration(getenv("PF_SESSION_TTL", "720h"))
	if err != nil {
		return Config{}, fmt.Errorf("PF_SESSION_TTL: %w", err)
	}
	if ttl < time.Minute {
		return Config{}, fmt.Errorf("PF_SESSION_TTL must be at least 1m")
	}
	cfg.SessionTTL = ttl

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
