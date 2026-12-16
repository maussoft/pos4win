package security

import (
	"fmt"
	"sync"
	"time"
)

// RateLimiter is a per-key token bucket (jobs per minute).
type RateLimiter struct {
	PerMinute int

	mu      sync.Mutex
	buckets map[string]*bucket
	now     func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

func NewRateLimiter(perMinute int) *RateLimiter {
	return &RateLimiter{PerMinute: perMinute, buckets: map[string]*bucket{}, now: time.Now}
}

// Allow takes n tokens for key, or reports an error when the budget is spent.
func (r *RateLimiter) Allow(key string, n int) error {
	if r == nil || r.PerMinute <= 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	b, ok := r.buckets[key]
	capacity := float64(r.PerMinute)
	if !ok {
		b = &bucket{tokens: capacity, last: now}
		r.buckets[key] = b
	}
	b.tokens += now.Sub(b.last).Minutes() * capacity
	if b.tokens > capacity {
		b.tokens = capacity
	}
	b.last = now
	if b.tokens < float64(n) {
		return fmt.Errorf("print rate limit reached (%d jobs per minute)", r.PerMinute)
	}
	b.tokens -= float64(n)
	return nil
}
