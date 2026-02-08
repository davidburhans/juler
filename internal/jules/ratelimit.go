package jules

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// WaitCallback is called when the rate limiter is waiting
type WaitCallback func(reason string, duration time.Duration)

// RateLimiter implements a token bucket rate limiter with global cooldown
type RateLimiter struct {
	tokens         float64
	maxTokens      float64
	refillRate     float64 // tokens per second
	lastRefillTime time.Time
	
	// Global cooldown - when we hit 429s, pause all requests
	cooldownUntil  time.Time
	
	// Callback for when we're waiting
	onWait WaitCallback
	
	waiting int32 // atomic counter of waiting goroutines
	
	mu             sync.Mutex
}

// NewRateLimiter creates a new rate limiter
// maxTokens is the bucket size, refillRate is tokens added per second
func NewRateLimiter(maxTokens, refillRate float64) *RateLimiter {
	return &RateLimiter{
		tokens:         maxTokens,
		maxTokens:      maxTokens,
		refillRate:     refillRate,
		lastRefillTime: time.Now(),
	}
}

// GetWaitingCount returns the number of goroutines currently waiting for tokens
func (r *RateLimiter) GetWaitingCount() int {
	return int(atomic.LoadInt32(&r.waiting))
}

// SetOnWait sets a callback for when the rate limiter is waiting
func (r *RateLimiter) SetOnWait(callback WaitCallback) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onWait = callback
}

// TriggerCooldown disables all requests for the specified duration
// Call this when receiving a 429 response
func (r *RateLimiter) TriggerCooldown(duration time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	newCooldown := time.Now().Add(duration)
	if newCooldown.After(r.cooldownUntil) {
		r.cooldownUntil = newCooldown
	}
	// Drain all tokens to prevent burst after cooldown
	r.tokens = 0
}

// Wait blocks until a token is available and cooldown has passed
func (r *RateLimiter) Wait(reason string) {
	atomic.AddInt32(&r.waiting, 1)
	defer atomic.AddInt32(&r.waiting, -1)

	r.mu.Lock()
	
	// Check for global cooldown first
	if time.Now().Before(r.cooldownUntil) {
		waitTime := time.Until(r.cooldownUntil)
		callback := r.onWait
		r.mu.Unlock()
		
		if callback != nil {
			callback(fmt.Sprintf("%s (cooling down)", reason), waitTime)
		}
		time.Sleep(waitTime)
		r.mu.Lock()
	}
	
	// Refill tokens based on elapsed time
	now := time.Now()
	elapsed := now.Sub(r.lastRefillTime).Seconds()
	r.tokens += elapsed * r.refillRate
	if r.tokens > r.maxTokens {
		r.tokens = r.maxTokens
	}
	r.lastRefillTime = now

	// If we have tokens, consume one and return immediately
	if r.tokens >= 1 {
		r.tokens--
		r.mu.Unlock()
		return
	}

	// Calculate wait time for next token
	waitTime := time.Duration((1 - r.tokens) / r.refillRate * float64(time.Second))
	callback := r.onWait
	r.mu.Unlock()
	
	if callback != nil && waitTime > 1*time.Second {
		callback(reason, waitTime)
	}
	time.Sleep(waitTime)
	
	r.mu.Lock()
	r.tokens = 0 // Consumed the token we waited for
	r.lastRefillTime = time.Now()
	r.mu.Unlock()
}



