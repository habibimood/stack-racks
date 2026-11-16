package main

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/auth"
	"personalfinance/backend/internal/dbtest"
)

func TestSetPasswordInput(t *testing.T) {
	const pw = "smoke test password 123"
	tests := []struct {
		name  string
		input string
	}{
		{"unix newline", pw + "\n"},
		{"windows newline", pw + "\r\n"},
		{"no newline", pw},
		{"PowerShell 5.1 pipe (BOM + CRLF)", utf8BOM + pw + "\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := auth.NewService(dbtest.New(t), time.Hour)
			ctx := context.Background()
			if err := setPassword(ctx, svc, strings.NewReader(tt.input), io.Discard); err != nil {
				t.Fatalf("setPassword: %v", err)
			}
			if _, _, err := svc.Login(ctx, pw); err != nil {
				t.Fatalf("login with the typed password failed: %v", err)
			}
		})
	}

	t.Run("spaces inside the password are kept", func(t *testing.T) {
		svc := auth.NewService(dbtest.New(t), time.Hour)
		ctx := context.Background()
		if err := setPassword(ctx, svc, strings.NewReader("  padded password  \n"), io.Discard); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.Login(ctx, "  padded password  "); err != nil {
			t.Fatalf("login: %v", err)
		}
	})
}
