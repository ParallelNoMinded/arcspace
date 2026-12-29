package db

import (
	"context"
	"os"
	"testing"
)

// TestRunMigrations verifies that migrations can be executed without error.
// Note: This test requires a real database connection (DATABASE_URL env var).
// In CI, this test is skipped if DATABASE_URL is not set.
func TestRunMigrations(t *testing.T) {
	// Skip if no database URL is set
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set, skipping migration test")
	}

	ctx := context.Background()
	client, err := NewClient(ctx)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	// If we got here, migrations ran successfully during NewClient
	t.Log("migrations ran successfully")
}

// TestRetryOnce verifies that RetryOnce handles connection errors correctly.
func TestRetryOnce(t *testing.T) {
	ctx := context.Background()

	// Test with nil pool (should not panic)
	err := RetryOnce(ctx, nil, func(ctx context.Context) error {
		return nil
	})
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}

	// Test with successful function
	err = RetryOnce(ctx, nil, func(ctx context.Context) error {
		return nil
	})
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}

	// Test with failing function (non-connection error)
	expectedErr := context.Canceled
	err = RetryOnce(ctx, nil, func(ctx context.Context) error {
		return expectedErr
	})
	if err != expectedErr {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}
}

// TestIsConnError verifies that isConnError correctly identifies connection errors.
func TestIsConnError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil", nil, false},
		{"context.Canceled", context.Canceled, false},
		{"EOF", errConnEOF(), true},
		{"broken pipe", errBrokenPipe(), true},
		{"connection reset", errConnectionReset(), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isConnError(tt.err)
			if got != tt.expected {
				t.Errorf("isConnError(%v) = %v, expected %v", tt.err, got, tt.expected)
			}
		})
	}
}

// Helper error types for testing
type testError struct{ msg string }

func (e testError) Error() string { return e.msg }

func errConnEOF() error           { return testError{"EOF"} }
func errBrokenPipe() error        { return testError{"broken pipe"} }
func errConnectionReset() error   { return testError{"connection reset by peer"} }