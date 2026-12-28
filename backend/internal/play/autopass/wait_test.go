package autopass

import (
	"testing"
	"time"
)

func TestEndAndDue(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { m := start.Add(d); return &m }
	for name, tc := range map[string]struct {
		marked   *time.Time
		end, due time.Duration
	}{
		"not marked":              {nil, 30 * time.Second, 32 * time.Second},
		"marked before the start": {at(-time.Minute), 120 * time.Second, 122 * time.Second},
		"marked at the start":     {at(0), 120 * time.Second, 122 * time.Second},
		"marked after the start":  {at(25 * time.Second), 145 * time.Second, 147 * time.Second},
	} {
		if got, want := End(start, tc.marked), start.Add(tc.end); !got.Equal(want) {
			t.Errorf("%s: End = %v, want %v", name, got, want)
		}
		if got, want := Due(start, tc.marked), start.Add(tc.due); !got.Equal(want) {
			t.Errorf("%s: Due = %v, want %v", name, got, want)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()
	for failures, want := range []time.Duration{5, 10, 20, 40, 60, 60} {
		if got := retryDelay(failures); got != want*time.Second {
			t.Errorf("after %d failures = %v, want %v", failures, got, want*time.Second)
		}
	}
	if got := retryDelay(1000); got != time.Minute {
		t.Errorf("after 1000 failures = %v, want %v", got, time.Minute)
	}
}
