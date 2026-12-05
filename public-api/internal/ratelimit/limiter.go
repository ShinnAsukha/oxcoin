package ratelimit

import (
	"sync"
	"time"
)

const defaultMaxBuckets = 10000

// IPLimiter is a bounded, thread-safe per-IP token-bucket rate limiter.
// It evicts stale buckets to prevent unbounded memory growth under IP-spoofed floods.
type IPLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*bucket
	rate       float64
	burst      float64
	maxBuckets int
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewIPLimiter creates a rate limiter allowing `rps` requests/sec with `burst` capacity per IP.
func NewIPLimiter(rps, burst float64) *IPLimiter {
	return &IPLimiter{
		buckets:    make(map[string]*bucket),
		rate:       rps,
		burst:      burst,
		maxBuckets: defaultMaxBuckets,
	}
}

// Allow reports whether a request from ip is permitted at the current time.
func (l *IPLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	b, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) >= l.maxBuckets {
			l.evictStaleLocked(now)
		}
		l.buckets[ip] = &bucket{tokens: l.burst - 1, last: now}
		return true
	}

	elapsed := now.Sub(b.last).Seconds()
	b.tokens += elapsed * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now

	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}

func (l *IPLimiter) evictStaleLocked(now time.Time) {
	cutoff := now.Add(-5 * time.Minute)
	for k, v := range l.buckets {
		if v.last.Before(cutoff) {
			delete(l.buckets, k)
		}
	}
	// If still at capacity, drop oldest half-arbitrary entries to keep memory bounded
	for k := range l.buckets {
		if len(l.buckets) < l.maxBuckets {
			break
		}
		delete(l.buckets, k)
	}
}
