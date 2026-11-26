package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"personalfinance/backend/internal/config"
)

func clearEnv(t *testing.T) {
	for _, k := range []string{"PF_DB_PATH", "PF_LISTEN_ADDR", "PF_SESSION_TTL", "PF_SESSION_IDLE_TIMEOUT", "PF_PLAID_ENV", "PF_PLAID_CLIENT_ID",
		"PF_PLAID_SECRET", "PF_TOKEN_ENCRYPTION_KEY", "PF_PLAID_SYNC_INTERVAL", "PF_PLAID_LINK_CUSTOMIZATION", "PF_TEST_A", "PF_TEST_B", "PF_TEST_C", "PF_TEST_D"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Plaid.Enabled() || cfg.Plaid.Env != "sandbox" || cfg.Plaid.SyncInterval.Hours() != 24 {
		t.Fatalf("unexpected plaid defaults: %+v", cfg.Plaid)
	}
	if cfg.SessionIdle.Hours() != 336 {
		t.Fatalf("idle timeout default = %v, want 336h", cfg.SessionIdle)
	}
}

func TestSessionIdleTimeout(t *testing.T) {
	for v, ok := range map[string]bool{"0": true, "1h": true, "30s": false, "soon": false} {
		clearEnv(t)
		t.Setenv("PF_SESSION_IDLE_TIMEOUT", v)
		if _, err := config.Load(); (err == nil) != ok {
			t.Errorf("PF_SESSION_IDLE_TIMEOUT=%s: err = %v", v, err)
		}
	}
}

func TestLoadPlaidValidation(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{"complete sandbox", map[string]string{"PF_PLAID_CLIENT_ID": "id", "PF_PLAID_SECRET": "s", "PF_TOKEN_ENCRYPTION_KEY": "k"}, ""},
		{"secret without id", map[string]string{"PF_PLAID_SECRET": "s", "PF_TOKEN_ENCRYPTION_KEY": "k"}, "both"},
		{"missing key", map[string]string{"PF_PLAID_CLIENT_ID": "id", "PF_PLAID_SECRET": "s"}, "PF_TOKEN_ENCRYPTION_KEY"},
		{"production", map[string]string{"PF_PLAID_CLIENT_ID": "id", "PF_PLAID_SECRET": "s", "PF_TOKEN_ENCRYPTION_KEY": "k", "PF_PLAID_ENV": "production"}, ""},
		{"unknown environment", map[string]string{"PF_PLAID_CLIENT_ID": "id", "PF_PLAID_SECRET": "s", "PF_TOKEN_ENCRYPTION_KEY": "k", "PF_PLAID_ENV": "development"}, "sandbox\" or \"production"},
		{"sync too frequent", map[string]string{"PF_PLAID_SYNC_INTERVAL": "5m"}, "at least 1h"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			_, err := config.Load()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadDotEnv(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := string(rune(0xFEFF)) + "# comment\r\n\r\nPF_TEST_A=plain\r\nexport PF_TEST_B=\"quoted value\"\nPF_TEST_C='single'\nPF_TEST_D=already-set-in-file\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PF_TEST_D", "from-real-env")

	got, err := config.LoadDotEnv(filepath.Join(dir, "missing.env"), path)
	if err != nil || got != path {
		t.Fatalf("LoadDotEnv = %q, %v", got, err)
	}
	want := map[string]string{"PF_TEST_A": "plain", "PF_TEST_B": "quoted value", "PF_TEST_C": "single", "PF_TEST_D": "from-real-env"}
	for k, v := range want {
		if os.Getenv(k) != v {
			t.Errorf("%s = %q, want %q", k, os.Getenv(k), v)
		}
	}

	bad := filepath.Join(dir, "bad.env")
	os.WriteFile(bad, []byte("THIS_IS_A_SECRET_WITHOUT_EQUALS\n"), 0o600)
	_, err = config.LoadDotEnv(bad)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("bad line: err = %v (must not echo the line)", err)
	}

	if got, err := config.LoadDotEnv(filepath.Join(dir, "nope")); got != "" || err != nil {
		t.Fatalf("no file: %q, %v", got, err)
	}
}
