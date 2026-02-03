package retry

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"
)

// Policy defines retry behavior for pipeline steps
type Policy struct {
	// MaxAttempts is the maximum number of retry attempts (0 = no retry, -1 = infinite)
	MaxAttempts int

	// InitialBackoff is the initial delay before the first retry
	InitialBackoff time.Duration

	// MaxBackoff is the maximum backoff duration
	MaxBackoff time.Duration

	// BackoffMultiplier is the multiplier for exponential backoff
	BackoffMultiplier float64

	// Jitter adds randomness to backoff to prevent thundering herd
	Jitter bool

	// RetryableErrors is a list of error patterns that should trigger retry
	RetryableErrors []string
}

// DefaultPolicy returns a sensible default retry policy
func DefaultPolicy() *Policy {
	return &Policy{
		MaxAttempts:       3,
		InitialBackoff:    1 * time.Second,
		MaxBackoff:        30 * time.Second,
		BackoffMultiplier: 2.0,
		Jitter:            true,
		RetryableErrors: []string{
			"timeout",
			"connection refused",
			"temporary failure",
			"rate limit",
			"503",
			"502",
			"504",
		},
	}
}

// NoRetry returns a policy that never retries
func NoRetry() *Policy {
	return &Policy{
		MaxAttempts: 0,
	}
}

// AggressiveRetry returns a policy with more retry attempts
func AggressiveRetry() *Policy {
	return &Policy{
		MaxAttempts:       5,
		InitialBackoff:    500 * time.Millisecond,
		MaxBackoff:        60 * time.Second,
		BackoffMultiplier: 2.0,
		Jitter:            true,
		RetryableErrors: []string{
			"timeout",
			"connection",
			"temporary",
			"rate limit",
			"503",
			"502",
			"504",
			"429",
		},
	}
}

// Controller manages retry logic for operations
type Controller struct {
	policy *Policy
}

// NewController creates a new retry controller with the given policy
func NewController(policy *Policy) *Controller {
	if policy == nil {
		policy = DefaultPolicy()
	}
	return &Controller{
		policy: policy,
	}
}

// Execute runs the given function with retry logic
func (c *Controller) Execute(ctx context.Context, fn func() error) error {
	var lastErr error
	attempts := 0
	maxAttempts := c.policy.MaxAttempts

	if maxAttempts == 0 {
		// No retry, just execute once
		return fn()
	}

	for {
		attempts++
		
		// Execute the function
		err := fn()
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Check if we should retry
		if !c.shouldRetry(err, attempts, maxAttempts) {
			return fmt.Errorf("after %d attempts: %w", attempts, lastErr)
		}

		// Calculate backoff duration
		backoff := c.calculateBackoff(attempts)

		// Wait for backoff period (or until context is cancelled)
		select {
		case <-ctx.Done():
			return fmt.Errorf("context cancelled after %d attempts: %w", attempts, ctx.Err())
		case <-time.After(backoff):
			// Continue to next retry
		}
	}
}

// shouldRetry determines if the error is retryable
func (c *Controller) shouldRetry(err error, attempts int, maxAttempts int) bool {
	// Check attempt limit (-1 means infinite retries)
	if maxAttempts > 0 && attempts >= maxAttempts {
		return false
	}

	// Check if error is retryable
	if len(c.policy.RetryableErrors) == 0 {
		// No specific patterns, retry all errors
		return true
	}

	errMsg := err.Error()
	for _, pattern := range c.policy.RetryableErrors {
		if contains(errMsg, pattern) {
			return true
		}
	}

	return false
}

// calculateBackoff computes the backoff duration for the given attempt
func (c *Controller) calculateBackoff(attempt int) time.Duration {
	// Exponential backoff: initialBackoff * (multiplier ^ (attempt - 1))
	backoff := float64(c.policy.InitialBackoff) * math.Pow(c.policy.BackoffMultiplier, float64(attempt-1))

	// Cap at max backoff
	if backoff > float64(c.policy.MaxBackoff) {
		backoff = float64(c.policy.MaxBackoff)
	}

	duration := time.Duration(backoff)

	// Add jitter if enabled (random +/- 25%)
	if c.policy.Jitter {
		jitterRange := float64(duration) * 0.25
		jitter := (rand.Float64()*2 - 1) * jitterRange // Random value in [-jitterRange, +jitterRange]
		duration = time.Duration(float64(duration) + jitter)
	}

	return duration
}

// contains checks if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || 
		containsAt(s, substr, 0) || 
		containsRecursive(s, substr, 1))
}

func containsAt(s, substr string, start int) bool {
	if start+len(substr) > len(s) {
		return false
	}
	for i := 0; i < len(substr); i++ {
		if toLower(s[start+i]) != toLower(substr[i]) {
			return false
		}
	}
	return true
}

func containsRecursive(s, substr string, pos int) bool {
	if pos >= len(s) {
		return false
	}
	return containsAt(s, substr, pos) || containsRecursive(s, substr, pos+1)
}

func toLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 32
	}
	return b
}
