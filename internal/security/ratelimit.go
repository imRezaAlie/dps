// Package security contains reusable HTTP-layer protections (rate limiting,
// constant-time API key comparison) used by the transport package.
package security

import (
	"crypto/subtle"
	"sync"
	"time"
)

// Limiter is an in-memory token-bucket rate limiter keyed by client identity
// (typically IP). It is process-local; use a shared store if you run replicas.
type Limiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	rps      float64
	burst    float64
}

type visitor struct {
	tokens float64
	last   time.Time
}

// NewLimiter creates a token-bucket limiter that refills at rps tokens/second
// up to burst. Values are clamped to a safe minimum.
func NewLimiter(rps float64, burst int) *Limiter {
	if rps <= 0 {
		rps = 8
	}
	if burst <= 0 {
		burst = 16
	}
	l := &Limiter{
		visitors: make(map[string]*visitor),
		rps:      rps,
		burst:    float64(burst),
	}
	go l.gc()
	return l
}

// Allow reports whether the key may spend cost tokens.
func (l *Limiter) Allow(key string, cost float64) bool {
	if cost <= 0 {
		cost = 1
	}
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	v, ok := l.visitors[key]
	if !ok {
		v = &visitor{tokens: l.burst, last: now}
		l.visitors[key] = v
	}

	elapsed := now.Sub(v.last).Seconds()
	v.tokens += elapsed * l.rps
	if v.tokens > l.burst {
		v.tokens = l.burst
	}
	v.last = now

	if v.tokens < cost {
		return false
	}
	v.tokens -= cost
	return true
}

func (l *Limiter) gc() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-10 * time.Minute)
		l.mu.Lock()
		for k, v := range l.visitors {
			if v.last.Before(cutoff) {
				delete(l.visitors, k)
			}
		}
		l.mu.Unlock()
	}
}

// APIKeyMatch compares a provided secret with the configured key in constant time.
// Both empty is treated as a mismatch so callers must handle "auth disabled" separately.
func APIKeyMatch(configured, provided string) bool {
	if configured == "" || provided == "" {
		return false
	}
	a := []byte(configured)
	b := []byte(provided)
	if len(a) != len(b) {
		// Compare against itself so the function still takes a data-dependent-free path
		// for length mismatches without leaking the configured key length via panic.
		subtle.ConstantTimeCompare(a, a)
		return false
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}
