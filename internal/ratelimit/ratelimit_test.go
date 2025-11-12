package ratelimit

import (
	"sync"
	"testing"
	"time"
)

func TestTokenBucketAllow(t *testing.T) {
	// Create bucket with 3 tokens, refilling at 1 token/second
	bucket := NewTokenBucket(3, 1)

	// Should allow 3 requests immediately
	for i := 0; i < 3; i++ {
		if !bucket.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// 4th request should be denied (no tokens left)
	if bucket.Allow() {
		t.Error("4th request should be denied")
	}

	// Wait for 1.5 seconds to refill 1 token
	time.Sleep(1500 * time.Millisecond)

	// Should allow 1 more request
	if !bucket.Allow() {
		t.Error("Request after refill should be allowed")
	}

	// Should deny next request (no tokens again)
	if bucket.Allow() {
		t.Error("Request after consuming refilled token should be denied")
	}
}

func TestTokenBucketRemainingTokens(t *testing.T) {
	bucket := NewTokenBucket(5, 2) // 5 max tokens, 2 tokens/second

	// Check initial tokens
	remaining := bucket.RemainingTokens()
	if remaining != 5 {
		t.Errorf("Initial tokens = %v, want 5", remaining)
	}

	// Consume 2 tokens
	bucket.Allow()
	bucket.Allow()

	remaining = bucket.RemainingTokens()
	if remaining < 2.99 || remaining > 3.01 {
		t.Errorf("After consuming 2 tokens = %v, want ~3", remaining)
	}

	// Wait for refill (0.5 seconds = 1 token at 2 tokens/second)
	time.Sleep(500 * time.Millisecond)

	remaining = bucket.RemainingTokens()
	if remaining < 3.9 || remaining > 4.1 {
		t.Errorf("After 0.5s refill = %v, want ~4", remaining)
	}
}

func TestRateLimiterAllow(t *testing.T) {
	// Create limiter: 60 requests/minute = 1/second, burst of 3
	limiter := NewRateLimiter(60, 3)

	userID := "test_user_123"

	// Should allow 3 requests immediately (burst)
	for i := 0; i < 3; i++ {
		if !limiter.Allow(userID) {
			t.Errorf("Burst request %d should be allowed", i+1)
		}
	}

	// 4th request should be denied
	if limiter.Allow(userID) {
		t.Error("Request beyond burst should be denied")
	}

	// Wait for 1 second to refill 1 token
	time.Sleep(1100 * time.Millisecond)

	// Should allow 1 more request
	if !limiter.Allow(userID) {
		t.Error("Request after refill should be allowed")
	}
}

func TestRateLimiterMultipleUsers(t *testing.T) {
	limiter := NewRateLimiter(60, 2)

	user1 := "user1"
	user2 := "user2"

	// User 1 consumes 2 tokens
	if !limiter.Allow(user1) {
		t.Error("User 1 first request should be allowed")
	}
	if !limiter.Allow(user1) {
		t.Error("User 1 second request should be allowed")
	}
	if limiter.Allow(user1) {
		t.Error("User 1 third request should be denied")
	}

	// User 2 should still have tokens available
	if !limiter.Allow(user2) {
		t.Error("User 2 first request should be allowed")
	}
	if !limiter.Allow(user2) {
		t.Error("User 2 second request should be allowed")
	}
}

func TestRateLimiterConcurrency(t *testing.T) {
	limiter := NewRateLimiter(120, 10) // 120/min = 2/sec, burst 10

	userID := "concurrent_user"
	allowed := 0
	denied := 0
	mu := sync.Mutex{}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if limiter.Allow(userID) {
				mu.Lock()
				allowed++
				mu.Unlock()
			} else {
				mu.Lock()
				denied++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	// With burst of 10, we should allow exactly 10 requests
	if allowed != 10 {
		t.Errorf("Concurrent allowed = %v, want 10", allowed)
	}

	if denied != 10 {
		t.Errorf("Concurrent denied = %v, want 10", denied)
	}
}

func TestRateLimiterReset(t *testing.T) {
	limiter := NewRateLimiter(60, 2)

	userID := "reset_user"

	// Consume all tokens
	limiter.Allow(userID)
	limiter.Allow(userID)

	// Should be denied
	if limiter.Allow(userID) {
		t.Error("Request should be denied before reset")
	}

	// Reset the user
	limiter.Reset(userID)

	// Should be allowed again
	if !limiter.Allow(userID) {
		t.Error("Request should be allowed after reset")
	}
}

func TestRateLimiterRemainingTokens(t *testing.T) {
	limiter := NewRateLimiter(60, 5)

	userID := "tokens_user"

	// Check initial tokens
	remaining := limiter.RemainingTokens(userID)
	if remaining != 5 {
		t.Errorf("Initial remaining = %v, want 5", remaining)
	}

	// Consume 2 tokens
	limiter.Allow(userID)
	limiter.Allow(userID)

	remaining = limiter.RemainingTokens(userID)
	if remaining < 2.99 || remaining > 3.01 {
		t.Errorf("After consuming 2 = %v, want ~3", remaining)
	}
}

func TestRateLimiterCleanup(t *testing.T) {
	// This test verifies that the cleanup goroutine starts
	// We can't easily test the actual cleanup without mocking time
	limiter := NewRateLimiter(60, 2)

	// Create a bucket for a user
	limiter.Allow("cleanup_user")

	// Verify bucket was created
	limiter.mu.RLock()
	_, exists := limiter.buckets["cleanup_user"]
	limiter.mu.RUnlock()

	if !exists {
		t.Error("Bucket should exist after first request")
	}

	// Note: Actual cleanup testing would require time mocking
	// which is beyond the scope of this basic test
}

func TestTokenBucketRefill(t *testing.T) {
	bucket := NewTokenBucket(10, 5) // 10 max, 5 tokens/second

	// Consume 5 tokens
	for i := 0; i < 5; i++ {
		bucket.Allow()
	}

	remaining := bucket.RemainingTokens()
	if remaining < 4.99 || remaining > 5.01 {
		t.Errorf("After consuming 5 tokens = %v, want ~5", remaining)
	}

	// Wait 1 second (should refill 5 tokens)
	time.Sleep(1100 * time.Millisecond)

	remaining = bucket.RemainingTokens()
	// Should be close to 10 (5 remaining + 5 refilled)
	if remaining < 9.5 || remaining > 10 {
		t.Errorf("After 1s refill = %v, want ~10", remaining)
	}
}

func TestTokenBucketMaxCapacity(t *testing.T) {
	bucket := NewTokenBucket(3, 10) // 3 max, 10 tokens/second

	// Wait 2 seconds (would refill 20 tokens, but max is 3)
	time.Sleep(2 * time.Second)

	// Should not exceed max capacity
	remaining := bucket.RemainingTokens()
	if remaining > 3 {
		t.Errorf("Tokens exceeded max capacity: %v > 3", remaining)
	}

	// Should allow exactly 3 requests
	for i := 0; i < 3; i++ {
		if !bucket.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	if bucket.Allow() {
		t.Error("Request beyond capacity should be denied")
	}
}
