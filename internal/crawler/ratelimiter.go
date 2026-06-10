package crawler

import (
	"context"
	"sync"
	"time"
)

// RateLimiter implements a token bucket rate limiter per domain.
type RateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	defaultRPS float64 // requests per second
}

type bucket struct {
	tokens   float64
	maxToken float64
	lastTime time.Time
	rate     float64 // tokens per second
}

// NewRateLimiter creates a rate limiter with the given default requests-per-second.
func NewRateLimiter(defaultRPS float64) *RateLimiter {
	return &RateLimiter{
		buckets:    make(map[string]*bucket),
		defaultRPS: defaultRPS,
	}
}

// Wait blocks until a request to the given domain is allowed.
func (rl *RateLimiter) Wait(ctx context.Context, domain string) error {
	rl.mu.Lock()
	b, exists := rl.buckets[domain]
	if !exists {
		b = &bucket{
			tokens:   rl.defaultRPS,
			maxToken: rl.defaultRPS * 2,
			lastTime: time.Now(),
			rate:     rl.defaultRPS,
		}
		rl.buckets[domain] = b
	}
	rl.mu.Unlock()

	for {
		rl.mu.Lock()
		now := time.Now()
		elapsed := now.Sub(b.lastTime).Seconds()
		b.tokens += elapsed * b.rate
		if b.tokens > b.maxToken {
			b.tokens = b.maxToken
		}
		b.lastTime = now

		if b.tokens >= 1 {
			b.tokens--
			rl.mu.Unlock()
			return nil
		}
		rl.mu.Unlock()

		waitTime := time.Duration((1-b.tokens)/b.rate*1000) * time.Millisecond
		if waitTime < 10*time.Millisecond {
			waitTime = 10 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(waitTime):
		}
	}
}

// SetRate sets a custom rate for a specific domain.
func (rl *RateLimiter) SetRate(domain string, rps float64) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if b, exists := rl.buckets[domain]; exists {
		b.rate = rps
		b.maxToken = rps * 2
	} else {
		rl.buckets[domain] = &bucket{
			tokens: rps, maxToken: rps * 2,
			lastTime: time.Now(), rate: rps,
		}
	}
}

// Stats returns rate limiter stats for all domains.
func (rl *RateLimiter) Stats() map[string]map[string]interface{} {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	stats := make(map[string]map[string]interface{})
	for domain, b := range rl.buckets {
		stats[domain] = map[string]interface{}{
			"tokens": b.tokens, "rate": b.rate, "max": b.maxToken,
		}
	}
	return stats
}
