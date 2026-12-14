// Package auth guards the local service with one shared password.
//
// "Just a password" is the product decision; this package makes it as safe as
// that decision allows: constant-time comparison, a token-bucket limiter and a
// lockout after repeated failures.
package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

var (
	// ErrInvalid means the password did not match.
	ErrInvalid = errors.New("invalid password")
	// ErrLocked means too many failures happened recently.
	ErrLocked = errors.New("locked after too many failures")
	// ErrRateLimited means requests came too fast.
	ErrRateLimited = errors.New("rate limited")
)

// Guard checks passwords for the HTTP service.
type Guard struct {
	password    []byte
	limiter     *rate.Limiter
	maxFailures int
	lockFor     time.Duration

	mu          sync.Mutex
	failures    int
	lockedUntil time.Time
}

// NewGuard builds a guard. perMinute is the sustained request rate and burst
// the allowed spike.
func NewGuard(password string, perMinute float64, burst int) *Guard {
	if perMinute <= 0 {
		perMinute = 30
	}
	if burst <= 0 {
		burst = 10
	}
	return &Guard{
		password:    []byte(password),
		limiter:     rate.NewLimiter(rate.Limit(perMinute), burst),
		maxFailures: 8,
		lockFor:     2 * time.Minute,
	}
}

// Check validates one presented password.
func (g *Guard) Check(presented string) error {
	g.mu.Lock()
	if time.Now().Before(g.lockedUntil) {
		g.mu.Unlock()
		return ErrLocked
	}
	g.mu.Unlock()

	if !g.limiter.Allow() {
		return ErrRateLimited
	}

	if subtle.ConstantTimeCompare([]byte(presented), g.password) == 1 {
		g.mu.Lock()
		g.failures = 0
		g.mu.Unlock()
		return nil
	}

	g.mu.Lock()
	g.failures++
	if g.failures >= g.maxFailures {
		g.lockedUntil = time.Now().Add(g.lockFor)
		g.failures = 0
	}
	g.mu.Unlock()
	return ErrInvalid
}

// Bearer extracts a bearer token from an Authorization header.
func Bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}
