// Package ratelimit provides fixed-window request rate limiting with a Redis
// backend and an in-process fallback.
//
// A single-node, self-hosted MCPLoom needs no Redis: when no Redis URL is
// configured (or Redis is unreachable at startup) the in-memory limiter is used.
// Multi-replica deployments configure Redis so limits are shared across
// instances.
//
// Limiters fail open: if the backing store errors at request time, the request
// is allowed. A rate-limiter outage must never take down the gateway.
package ratelimit

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Rule is a limit of Limit events per Window.
type Rule struct {
	Limit  int
	Window time.Duration
}

// Limiter decides whether a request identified by key may proceed.
type Limiter interface {
	// Allow records one event for key and reports whether it is within rule for
	// the current window. A rule with Limit <= 0 means "unlimited".
	Allow(ctx context.Context, key string, rule Rule) bool
}

// New returns a Redis-backed limiter when redisURL is set and reachable,
// otherwise an in-memory limiter.
func New(ctx context.Context, redisURL string) Limiter {
	if redisURL == "" {
		return NewMemory()
	}
	r, err := newRedis(ctx, redisURL)
	if err != nil {
		slog.Warn("ratelimit: redis unavailable, using in-memory limiter", "error", err)
		return NewMemory()
	}
	slog.Info("ratelimit: using redis backend")
	return r
}

// Memory is an in-process fixed-window limiter, safe for concurrent use.
type Memory struct {
	mu        sync.Mutex
	buckets   map[string]*window
	lastSweep time.Time
}

type window struct {
	count   int
	resetAt time.Time
}

// NewMemory returns an empty in-memory limiter.
func NewMemory() *Memory {
	return &Memory{buckets: make(map[string]*window), lastSweep: time.Now()}
}

// Allow implements Limiter.
func (m *Memory) Allow(_ context.Context, key string, rule Rule) bool {
	if rule.Limit <= 0 {
		return true
	}
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	m.sweepLocked(now)

	w := m.buckets[key]
	if w == nil || now.After(w.resetAt) {
		w = &window{resetAt: now.Add(rule.Window)}
		m.buckets[key] = w
	}
	w.count++
	return w.count <= rule.Limit
}

// sweepLocked drops expired buckets occasionally so memory stays bounded by the
// number of distinct keys seen within a sweep interval.
func (m *Memory) sweepLocked(now time.Time) {
	if now.Sub(m.lastSweep) < 5*time.Minute {
		return
	}
	for k, w := range m.buckets {
		if now.After(w.resetAt) {
			delete(m.buckets, k)
		}
	}
	m.lastSweep = now
}
