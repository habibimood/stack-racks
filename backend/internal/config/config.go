// Package config loads server settings from environment variables, optionally
// seeded from a .env file.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	DBPath     string
	ListenAddr string
	SessionTTL time.Duration
	// SessionIdle ends a session unused for this long; 0 turns it off.
	SessionIdle time.Duration

	Plaid PlaidConfig
}

type PlaidConfig struct {
	Env      string // "sandbox" or "production"; use a separate PF_DB_PATH for each
	ClientID string
	Secret   string
	// TokenKey is the base64 32-byte key that encrypts Plaid access tokens.
	TokenKey     string
	SyncInterval time.Duration
	// LinkCustomization is the Plaid Dashboard Link customization to use;
	// empty means the one named "default".
	LinkCustomization string
}

// Enabled reports whether Plaid credentials were provided.
func (p PlaidConfig) Enabled() bool { return p.ClientID != "" || p.Secret != "" }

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
		return Config{}, errors.New("PF_SESSION_TTL must be at least 1m")
	}
	cfg.SessionTTL = ttl

	idle, err := time.ParseDuration(getenv("PF_SESSION_IDLE_TIMEOUT", "336h"))
	if err != nil {
		return Config{}, fmt.Errorf("PF_SESSION_IDLE_TIMEOUT: %w", err)
	}
	if idle != 0 && idle < time.Minute {
		return Config{}, errors.New("PF_SESSION_IDLE_TIMEOUT must be 0 (off) or at least 1m")
	}
	cfg.SessionIdle = idle

	cfg.Plaid = PlaidConfig{
		Env:      getenv("PF_PLAID_ENV", "sandbox"),
		ClientID: os.Getenv("PF_PLAID_CLIENT_ID"),
		Secret:   os.Getenv("PF_PLAID_SECRET"),
		TokenKey: os.Getenv("PF_TOKEN_ENCRYPTION_KEY"),

		LinkCustomization: strings.TrimSpace(os.Getenv("PF_PLAID_LINK_CUSTOMIZATION")),
	}
	interval, err := time.ParseDuration(getenv("PF_PLAID_SYNC_INTERVAL", "24h"))
	if err != nil {
		return Config{}, fmt.Errorf("PF_PLAID_SYNC_INTERVAL: %w", err)
	}
	if interval < time.Hour {
		return Config{}, errors.New("PF_PLAID_SYNC_INTERVAL must be at least 1h")
	}
	cfg.Plaid.SyncInterval = interval

	if cfg.Plaid.Enabled() {
		if cfg.Plaid.ClientID == "" || cfg.Plaid.Secret == "" {
			return Config{}, errors.New("set both PF_PLAID_CLIENT_ID and PF_PLAID_SECRET, or neither")
		}
		if cfg.Plaid.TokenKey == "" {
			return Config{}, errors.New("PF_TOKEN_ENCRYPTION_KEY is required when Plaid is configured")
		}
		if cfg.Plaid.Env != "sandbox" && cfg.Plaid.Env != "production" {
			return Config{}, errors.New(`PF_PLAID_ENV must be "sandbox" or "production"`)
		}
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
