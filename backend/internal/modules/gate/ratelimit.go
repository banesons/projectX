package gate

import (
	"sync"
	"time"
)

// RateLimiter tracks failed attempts (and optional burst limits) in a sliding 1-minute window.
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
	nowFn   func() time.Time
}

// NewRateLimiter creates a RateLimiter.
func NewRateLimiter(nowFn func() time.Time) *RateLimiter {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &RateLimiter{
		buckets: make(map[string][]time.Time),
		nowFn:   nowFn,
	}
}

// Allow checks whether key has fewer than limit entries in the trailing window.
func (rl *RateLimiter) Allow(key string, limit int, window time.Duration) bool {
	if rl == nil || limit <= 0 {
		return true
	}
	now := rl.nowFn().UTC()
	cutoff := now.Add(-window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	entries := pruneOlder(rl.buckets[key], cutoff)
	if len(entries) == 0 {
		delete(rl.buckets, key)
	} else {
		rl.buckets[key] = entries
	}
	return len(entries) < limit
}

// Record increments the counter for key at the current timestamp.
func (rl *RateLimiter) Record(key string, window time.Duration) int {
	if rl == nil {
		return 0
	}
	now := rl.nowFn().UTC()
	cutoff := now.Add(-window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	entries := append(pruneOlder(rl.buckets[key], cutoff), now)
	rl.buckets[key] = entries
	return len(entries)
}

// Reset clears recorded attempts for key.
func (rl *RateLimiter) Reset(key string) {
	if rl == nil {
		return
	}
	rl.mu.Lock()
	delete(rl.buckets, key)
	rl.mu.Unlock()
}

func pruneOlder(items []time.Time, cutoff time.Time) []time.Time {
	if len(items) == 0 {
		return nil
	}
	out := items[:0]
	for _, ts := range items {
		if ts.After(cutoff) {
			out = append(out, ts)
		}
	}
	return out
}
