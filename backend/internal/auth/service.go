// Package auth handles the single user's password and bearer-token sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
)

const (
	MinPasswordLength = 12
	MaxPasswordLength = 256 // bounds argon2 input; far beyond any real password
	tokenBytes        = 32
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrPasswordNotSet     = errors.New("no password has been set; run set-password")
	ErrInvalidSession     = errors.New("invalid or expired session")
	ErrPasswordTooShort   = fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	ErrPasswordTooLong    = fmt.Errorf("password must be at most %d characters", MaxPasswordLength)
)

type Service struct {
	db  *sql.DB
	q   *db.Queries
	ttl time.Duration
	// idle ends a session that hasn't been used for this long; 0 means never.
	idle time.Duration
	now  func() time.Time
}

func NewService(conn *sql.DB, ttl time.Duration) *Service {
	return &Service{db: conn, q: db.New(conn), ttl: ttl, now: time.Now}
}

// SetIdleTimeout ends sessions unused for d (0 turns it off).
func (s *Service) SetIdleTimeout(d time.Duration) { s.idle = d }

// SetNow overrides the clock (tests only).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

// Session is what the API exposes about a session. It never holds the token.
type Session struct {
	ID        int64
	ExpiresAt time.Time
}

// SetPassword sets or replaces the password and revokes every existing session.
func (s *Service) SetPassword(ctx context.Context, password string) error {
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLength {
		return ErrPasswordTooShort
	}
	if n > MaxPasswordLength {
		return ErrPasswordTooLong
	}

	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	if err := q.UpsertPasswordHash(ctx, db.UpsertPasswordHashParams{
		PasswordHash: hash,
		UpdatedAt:    database.FormatTimestamp(s.now()),
	}); err != nil {
		return fmt.Errorf("store password hash: %w", err)
	}
	if err := q.DeleteAllSessions(ctx); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return tx.Commit()
}

// Login checks the password and, on success, creates a session. The returned
// token is shown to the client once; only its SHA-256 is stored.
func (s *Service) Login(ctx context.Context, password string) (token string, sess Session, err error) {
	if utf8.RuneCountInString(password) > MaxPasswordLength {
		return "", Session{}, ErrInvalidCredentials
	}

	hash, err := s.q.GetPasswordHash(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Session{}, ErrPasswordNotSet
	}
	if err != nil {
		return "", Session{}, fmt.Errorf("load password hash: %w", err)
	}

	ok, err := VerifyPassword(password, hash)
	if err != nil {
		return "", Session{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return "", Session{}, ErrInvalidCredentials
	}

	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", Session{}, fmt.Errorf("generate token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)

	now := s.now()
	expires := now.Add(s.ttl).UTC().Truncate(time.Second)
	nowStr := database.FormatTimestamp(now)

	// Opportunistic cleanup; failure here should not block login.
	_ = s.q.DeleteExpiredSessions(ctx, nowStr)

	if err := s.q.CreateSession(ctx, db.CreateSessionParams{
		TokenHash: hashToken(token),
		CreatedAt: nowStr,
		ExpiresAt: database.FormatTimestamp(expires),
	}); err != nil {
		return "", Session{}, fmt.Errorf("create session: %w", err)
	}
	return token, Session{ExpiresAt: expires}, nil
}

// Authenticate returns the session for a valid, unexpired token.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrInvalidSession
	}
	now := database.FormatTimestamp(s.now())
	row, err := s.q.GetActiveSession(ctx, db.GetActiveSessionParams{
		TokenHash: hashToken(token),
		Now:       now,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrInvalidSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("load session: %w", err)
	}
	expires, err := database.ParseTimestamp(row.ExpiresAt)
	if err != nil {
		return Session{}, err
	}
	if s.idle > 0 {
		lastUsed, err := database.ParseTimestamp(row.LastUsedAt)
		if err != nil {
			return Session{}, err
		}
		if !s.now().Before(lastUsed.Add(s.idle)) {
			// Idle too long: revoke it so the token can't come back.
			if err := s.q.DeleteSessionByTokenHash(ctx, row.TokenHash); err != nil {
				return Session{}, fmt.Errorf("delete idle session: %w", err)
			}
			return Session{}, ErrInvalidSession
		}
	}
	if err := s.q.TouchSession(ctx, db.TouchSessionParams{LastUsedAt: now, ID: row.ID}); err != nil {
		return Session{}, fmt.Errorf("touch session: %w", err)
	}
	return Session{ID: row.ID, ExpiresAt: expires}, nil
}

// Logout revokes the session for token. Unknown tokens are not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.q.DeleteSessionByTokenHash(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// LogoutAll revokes every session, on every device, including the caller's.
func (s *Service) LogoutAll(ctx context.Context) error {
	if err := s.q.DeleteAllSessions(ctx); err != nil {
		return fmt.Errorf("delete sessions: %w", err)
	}
	return nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
