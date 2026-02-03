package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDefaultPolicy(t *testing.T) {
	policy := DefaultPolicy()
	
	if policy.MaxAttempts != 3 {
		t.Errorf("expected 3 max attempts, got %d", policy.MaxAttempts)
	}
	
	if policy.InitialBackoff != 1*time.Second {
		t.Errorf("expected 1s initial backoff, got %v", policy.InitialBackoff)
	}
}

func TestNoRetry(t *testing.T) {
	policy := NoRetry()
	
	if policy.MaxAttempts != 0 {
		t.Errorf("expected 0 max attempts, got %d", policy.MaxAttempts)
	}
}

func TestExecuteSuccess(t *testing.T) {
	controller := NewController(DefaultPolicy())
	
	executed := false
	err := controller.Execute(context.Background(), func() error {
		executed = true
		return nil
	})
	
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	
	if !executed {
		t.Error("function was not executed")
	}
}

func TestExecuteRetry(t *testing.T) {
	policy := &Policy{
		MaxAttempts:       3,
		InitialBackoff:    10 * time.Millisecond,
		MaxBackoff:        100 * time.Millisecond,
		BackoffMultiplier: 2.0,
		Jitter:            false,
		RetryableErrors:   []string{"temporary"},
	}
	controller := NewController(policy)
	
	attempts := 0
	err := controller.Execute(context.Background(), func() error {
		attempts++
		if attempts < 3 {
			return errors.New("temporary failure")
		}
		return nil
	})
	
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}

func TestExecuteNonRetryableError(t *testing.T) {
	policy := &Policy{
		MaxAttempts:       3,
		InitialBackoff:    10 * time.Millisecond,
		MaxBackoff:        100 * time.Millisecond,
		BackoffMultiplier: 2.0,
		Jitter:            false,
		RetryableErrors:   []string{"temporary"},
	}
	controller := NewController(policy)
	
	attempts := 0
	err := controller.Execute(context.Background(), func() error {
		attempts++
		return errors.New("fatal error")
	})
	
	if err == nil {
		t.Error("expected error, got nil")
	}
	
	if attempts != 1 {
		t.Errorf("expected 1 attempt, got %d", attempts)
	}
}

func TestCalculateBackoff(t *testing.T) {
	policy := &Policy{
		InitialBackoff:    1 * time.Second,
		MaxBackoff:        10 * time.Second,
		BackoffMultiplier: 2.0,
		Jitter:            false,
	}
	controller := NewController(policy)
	
	tests := []struct {
		attempt  int
		expected time.Duration
	}{
		{1, 1 * time.Second},  // 1 * 2^0
		{2, 2 * time.Second},  // 1 * 2^1
		{3, 4 * time.Second},  // 1 * 2^2
		{4, 8 * time.Second},  // 1 * 2^3
		{5, 10 * time.Second}, // capped at max
	}
	
	for _, tt := range tests {
		backoff := controller.calculateBackoff(tt.attempt)
		if backoff != tt.expected {
			t.Errorf("attempt %d: expected %v, got %v", tt.attempt, tt.expected, backoff)
		}
	}
}
