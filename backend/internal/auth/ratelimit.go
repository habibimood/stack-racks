package auth

import (
	"sync"
	"time"
)

// LoginLimiter throttles failed logins per client address, in memory.
// After FreeAttempts consecutive failures, each further failure locks the
// client out for BaseLockout, doubling each time up to MaxLockout.
// A successful login clears the record. State resets on server restart,
// which is acceptable for a single-user, Tailscale-only server.
type LoginLimiter struct {
	FreeAttempts int
	BaseLockout  time.Duration
	MaxLockout   time.Duration

	mu      sync.Mutex
	clients map[string]*loginRecord
	now     func() time.Time
}

type loginRecord struct {
	failures    int
	lockedUntil time.Time
	lastSeen    time.Time
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{
		FreeAttempts: 5,
		BaseLockout:  30 * time.Second,
		MaxLockout:   15 * time.Minute,
		clients:      make(map[string]*loginRecord),
		now:          time.Now,
	}
}

// SetNow overrides the clock (tests only).
func (l *LoginLimiter) SetNow(now func() time.Time) { l.now = now }

// Allow reports whether client may attempt a login now. If not, it returns
// how long the client must wait.
func (l *LoginLimiter) Allow(client string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec, ok := l.clients[client]
	if !ok {
		return true, 0
	}
	if wait := rec.lockedUntil.Sub(l.now()); wait > 0 {
		return false, wait
	}
	return true, 0
}

// Failure records a failed attempt for client.
func (l *LoginLimiter) Failure(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.prune(now)

	rec, ok := l.clients[client]
	if !ok {
		rec = &loginRecord{}
		l.clients[client] = rec
	}
	rec.failures++
	rec.lastSeen = now

	over := rec.failures - l.FreeAttempts
	if over < 0 {
		return
	}
	lock := l.BaseLockout
	for i := 0; i < over && lock < l.MaxLockout; i++ {
		lock *= 2
	}
	if lock > l.MaxLockout {
		lock = l.MaxLockout
	}
	rec.lockedUntil = now.Add(lock)
}

// Success clears the record for client.
func (l *LoginLimiter) Success(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.clients, client)
}

// prune drops records idle for a day so the map cannot grow without bound.
func (l *LoginLimiter) prune(now time.Time) {
	for k, rec := range l.clients {
		if now.Sub(rec.lastSeen) > 24*time.Hour && !rec.lockedUntil.After(now) {
			delete(l.clients, k)
		}
	}
}
