package auth_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/auth"
	"personalfinance/backend/internal/dbtest"
)

const goodPassword = "correct horse battery staple"

func TestHashAndVerifyPassword(t *testing.T) {
	h1, err := auth.HashPassword(goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := auth.HashPassword(goodPassword)
	if h1 == h2 {
		t.Error("two hashes of the same password should differ (random salt)")
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Errorf("unexpected hash format: %s", h1[:30])
	}

	tests := []struct {
		name     string
		password string
		hash     string
		want     bool
		wantErr  bool
	}{
		{"correct", goodPassword, h1, true, false},
		{"wrong", "wrong password!!", h1, false, false},
		{"empty", "", h1, false, false},
		{"case differs", strings.ToUpper(goodPassword), h1, false, false},
		{"malformed hash", goodPassword, "$argon2id$garbage", false, true},
		{"wrong algorithm", goodPassword, "$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := auth.VerifyPassword(tt.password, tt.hash)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newService(t *testing.T) (*auth.Service, *fakeClock) {
	t.Helper()
	conn := dbtest.New(t)
	svc := auth.NewService(conn, time.Hour)
	clock := &fakeClock{t: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	svc.SetNow(clock.Now)
	return svc, clock
}

func TestSetPasswordValidation(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()

	tests := []struct {
		name     string
		password string
		want     error
	}{
		{"too short", "short", auth.ErrPasswordTooShort},
		{"11 chars", strings.Repeat("a", 11), auth.ErrPasswordTooShort},
		{"12 chars ok", strings.Repeat("a", 12), nil},
		{"too long", strings.Repeat("a", 257), auth.ErrPasswordTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := svc.SetPassword(ctx, tt.password); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLoginBeforePasswordSet(t *testing.T) {
	svc, _ := newService(t)
	_, _, err := svc.Login(context.Background(), goodPassword)
	if !errors.Is(err, auth.ErrPasswordNotSet) {
		t.Fatalf("err = %v, want ErrPasswordNotSet", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	svc, clock := newService(t)
	ctx := context.Background()
	if err := svc.SetPassword(ctx, goodPassword); err != nil {
		t.Fatal(err)
	}

	if _, _, err := svc.Login(ctx, "not the password"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: err = %v", err)
	}

	token, sess, err := svc.Login(ctx, goodPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if len(token) < 40 {
		t.Fatalf("token too short: %d chars", len(token))
	}
	if want := clock.t.Add(time.Hour); !sess.ExpiresAt.Equal(want) {
		t.Fatalf("expires = %v, want %v", sess.ExpiresAt, want)
	}

	if _, err := svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("authenticate fresh token: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token+"x"); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("tampered token: err = %v", err)
	}
	if _, err := svc.Authenticate(ctx, ""); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("empty token: err = %v", err)
	}

	// Expiry boundary: valid just before, invalid at expiry.
	clock.Advance(time.Hour - time.Second)
	if _, err := svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("token should still be valid 1s before expiry: %v", err)
	}
	clock.Advance(time.Second)
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("token at expiry: err = %v, want ErrInvalidSession", err)
	}
}

func TestLogoutRevokesOnlyThatSession(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	if err := svc.SetPassword(ctx, goodPassword); err != nil {
		t.Fatal(err)
	}
	web, _, _ := svc.Login(ctx, goodPassword)
	phone, _, _ := svc.Login(ctx, goodPassword)

	if err := svc.Logout(ctx, web); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, web); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("logged-out token: err = %v", err)
	}
	if _, err := svc.Authenticate(ctx, phone); err != nil {
		t.Fatalf("other session should survive: %v", err)
	}
	if err := svc.Logout(ctx, "unknown-token"); err != nil {
		t.Fatalf("logout of unknown token should be a no-op: %v", err)
	}
}

func TestSetPasswordRevokesAllSessions(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	if err := svc.SetPassword(ctx, goodPassword); err != nil {
		t.Fatal(err)
	}
	token, _, _ := svc.Login(ctx, goodPassword)

	if err := svc.SetPassword(ctx, "a different long password"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("old session after password change: err = %v", err)
	}
	if _, _, err := svc.Login(ctx, goodPassword); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("old password: err = %v", err)
	}
}

func TestRawTokenIsNeverStored(t *testing.T) {
	conn := dbtest.New(t)
	svc := auth.NewService(conn, time.Hour)
	ctx := context.Background()
	if err := svc.SetPassword(ctx, goodPassword); err != nil {
		t.Fatal(err)
	}
	token, _, err := svc.Login(ctx, goodPassword)
	if err != nil {
		t.Fatal(err)
	}

	rows, err := conn.QueryContext(ctx, "SELECT token_hash, created_at, expires_at, last_used_at FROM sessions")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var hash []byte
		var a, b, c string
		if err := rows.Scan(&hash, &a, &b, &c); err != nil {
			t.Fatal(err)
		}
		if len(hash) != 32 {
			t.Errorf("token_hash length = %d, want 32", len(hash))
		}
		if bytes.Contains(hash, []byte(token)) || strings.Contains(a+b+c, token) {
			t.Error("raw token found in sessions table")
		}
	}

	var stored string
	if err := conn.QueryRowContext(ctx, "SELECT password_hash FROM user_credentials").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, goodPassword) {
		t.Error("plaintext password found in user_credentials")
	}
}

func TestLoginLimiter(t *testing.T) {
	l := auth.NewLoginLimiter()
	clock := &fakeClock{t: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	l.SetNow(clock.Now)
	const ip = "100.64.0.1"

	for i := 0; i < 4; i++ {
		l.Failure(ip)
		if ok, _ := l.Allow(ip); !ok {
			t.Fatalf("locked out after only %d failures", i+1)
		}
	}

	l.Failure(ip) // 5th failure: lockout starts
	ok, wait := l.Allow(ip)
	if ok || wait != 30*time.Second {
		t.Fatalf("after 5 failures: ok=%v wait=%v, want locked for 30s", ok, wait)
	}
	if ok, _ := l.Allow("100.64.0.2"); !ok {
		t.Fatal("a different client must not be locked out")
	}

	clock.Advance(30 * time.Second)
	if ok, _ := l.Allow(ip); !ok {
		t.Fatal("lockout should have expired")
	}
	l.Failure(ip) // 6th: doubles
	if _, wait := l.Allow(ip); wait != time.Minute {
		t.Fatalf("after 6 failures: wait=%v, want 1m", wait)
	}

	for i := 0; i < 20; i++ {
		l.Failure(ip)
	}
	if _, wait := l.Allow(ip); wait != 15*time.Minute {
		t.Fatalf("lockout should cap at 15m, got %v", wait)
	}

	l.Success(ip)
	if ok, _ := l.Allow(ip); !ok {
		t.Fatal("success should clear the lockout")
	}
}

func TestIdleSessionsEnd(t *testing.T) {
	svc, clock := newService(t)
	svc.SetIdleTimeout(10 * time.Minute)
	ctx := context.Background()
	if err := svc.SetPassword(ctx, goodPassword); err != nil {
		t.Fatal(err)
	}
	tok, _, _ := svc.Login(ctx, goodPassword)

	// Each use pushes the idle deadline out.
	clock.Advance(9 * time.Minute)
	if _, err := svc.Authenticate(ctx, tok); err != nil {
		t.Fatalf("used within the idle window: %v", err)
	}
	clock.Advance(9 * time.Minute)
	if _, err := svc.Authenticate(ctx, tok); err != nil {
		t.Fatalf("used again within the window: %v", err)
	}
	clock.Advance(10 * time.Minute)
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("idle session: err = %v", err)
	}
	// It was revoked, not just refused: turning the timeout off doesn't bring it back.
	svc.SetIdleTimeout(0)
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrInvalidSession) {
		t.Fatalf("revoked idle session came back: err = %v", err)
	}
}

func TestLogoutAllRevokesEverySession(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	if err := svc.SetPassword(ctx, goodPassword); err != nil {
		t.Fatal(err)
	}
	web, _, _ := svc.Login(ctx, goodPassword)
	phone, _, _ := svc.Login(ctx, goodPassword)
	if err := svc.LogoutAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{web, phone} {
		if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrInvalidSession) {
			t.Fatalf("session survived logout-all: err = %v", err)
		}
	}
}
