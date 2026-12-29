package db

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRetryStale(t *testing.T) {
	t.Parallel()
	stale, other := errors.New("stale"), errors.New("other")

	t.Run("goes on past three tries until nothing changed", func(t *testing.T) {
		t.Parallel()
		tries := 0
		err := RetryStale(t.Context(), time.Minute, stale, func() error {
			if tries++; tries < 6 {
				return fmt.Errorf("try %d: %w", tries, stale)
			}
			return nil
		})
		if err != nil || tries != 6 {
			t.Errorf("RetryStale() = %v after %d tries, want nil after 6", err, tries)
		}
	})

	t.Run("gives the last refusal once the bound passed", func(t *testing.T) {
		t.Parallel()
		tries := 0
		err := RetryStale(t.Context(), 50*time.Millisecond, stale, func() error {
			tries++
			return fmt.Errorf("try %d: %w", tries, stale)
		})
		if !errors.Is(err, stale) || err.Error() != fmt.Sprintf("try %d: stale", tries) || tries < 2 {
			t.Errorf("RetryStale() = %v after %d tries, want the last refusal after more than one", err, tries)
		}
	})

	t.Run("another error ends it at once", func(t *testing.T) {
		t.Parallel()
		tries := 0
		err := RetryStale(t.Context(), time.Minute, stale, func() error { tries++; return other })
		if !errors.Is(err, other) || tries != 1 {
			t.Errorf("RetryStale() = %v after %d tries, want %v after 1", err, tries, other)
		}
	})
}

func TestRetryStaleStopsItsWaitsWithTheContext(t *testing.T) {
	t.Parallel()
	stale := errors.New("stale")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tries := 0
	err := RetryStale(ctx, time.Minute, stale, func() error {
		if tries++; tries == 2 {
			cancel()
		}
		return stale
	})
	if !errors.Is(err, context.Canceled) || errors.Is(err, stale) || tries != 2 {
		t.Errorf("RetryStale() = %v after %d tries, want context.Canceled after 2", err, tries)
	}
}
