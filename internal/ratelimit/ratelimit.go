package ratelimit

import (
	"sync"
	"time"
)

// TokenBucket implements a token bucket rate limiter
type TokenBucket struct {
	tokens         float64
	maxTokens      float64
	refillRate     float64 // tokens per second
	lastRefillTime time.Time
	mu             sync.Mutex
}

// NewTokenBucket creates a new token bucket rate limiter
func NewTokenBucket(maxTokens, tokensPerSecond float64) *TokenBucket {
	return &TokenBucket{
		tokens:         maxTokens,
		maxTokens:      maxTokens,
		refillRate:     tokensPerSecond,
		lastRefillTime: time.Now(),
	}
}

// Allow checks if a request is allowed and consumes a token if so
func (tb *TokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.refill()

	if tb.tokens >= 1 {
		tb.tokens--
		return true
	}

	return false
}

// refill adds tokens based on elapsed time
func (tb *TokenBucket) refill() {
	now := time.Now()
	elapsed := now.Sub(tb.lastRefillTime).Seconds()
	tb.lastRefillTime = now

	tb.tokens += elapsed * tb.refillRate
	if tb.tokens > tb.maxTokens {
		tb.tokens = tb.maxTokens
	}
}

// RemainingTokens returns the current number of tokens
func (tb *TokenBucket) RemainingTokens() float64 {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.refill()
	return tb.tokens
}

// RateLimiter manages rate limiting for multiple users
type RateLimiter struct {
	mu              sync.RWMutex
	buckets         map[string]*TokenBucket
	maxTokens       float64
	tokensPerSecond float64
	cleanupInterval time.Duration
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(requestsPerMinute, burstSize int) *RateLimiter {
	tokensPerSecond := float64(requestsPerMinute) / 60.0

	rl := &RateLimiter{
		buckets:         make(map[string]*TokenBucket),
		maxTokens:       float64(burstSize),
		tokensPerSecond: tokensPerSecond,
		cleanupInterval: 10 * time.Minute,
	}

	// Start cleanup goroutine
	go rl.cleanup()

	return rl
}

// Allow checks if a request from a user is allowed
func (rl *RateLimiter) Allow(userID string) bool {
	bucket := rl.getBucket(userID)
	return bucket.Allow()
}

// RemainingTokens returns remaining tokens for a user
func (rl *RateLimiter) RemainingTokens(userID string) float64 {
	bucket := rl.getBucket(userID)
	return bucket.RemainingTokens()
}

// getBucket gets or creates a token bucket for a user
func (rl *RateLimiter) getBucket(userID string) *TokenBucket {
	rl.mu.RLock()
	bucket, exists := rl.buckets[userID]
	rl.mu.RUnlock()

	if exists {
		return bucket
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Double-check after acquiring write lock
	if bucket, exists := rl.buckets[userID]; exists {
		return bucket
	}

	bucket = NewTokenBucket(rl.maxTokens, rl.tokensPerSecond)
	rl.buckets[userID] = bucket

	return bucket
}

// cleanup removes old buckets that haven't been used
func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(rl.cleanupInterval)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		now := time.Now()
		for userID, bucket := range rl.buckets {
			bucket.mu.Lock()
			idle := now.Sub(bucket.lastRefillTime)
			bucket.mu.Unlock()

			// Remove buckets idle for more than 30 minutes
			if idle > 30*time.Minute {
				delete(rl.buckets, userID)
			}
		}
		rl.mu.Unlock()
	}
}

// Reset resets the rate limiter for a user
func (rl *RateLimiter) Reset(userID string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	delete(rl.buckets, userID)
}
