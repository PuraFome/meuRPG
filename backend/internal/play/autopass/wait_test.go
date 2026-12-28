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
