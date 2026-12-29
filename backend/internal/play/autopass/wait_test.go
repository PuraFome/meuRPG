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
		if got, want := end(start, tc.marked), start.Add(tc.end); !got.Equal(want) {
			t.Errorf("%s: end = %v, want %v", name, got, want)
		}
		if got, want := Due(start, tc.marked, nil, start), start.Add(tc.due); !got.Equal(want) {
			t.Errorf("%s: Due = %v, want %v", name, got, want)
		}
	}
}

// The master's page still answering holds the pass for a wait past the last time it said so.
func TestDueHeld(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { m := start.Add(d); return &m }
	for name, tc := range map[string]struct {
		marked, held *time.Time
		due          time.Duration
	}{
		"held long ago":            {nil, at(-time.Minute), 32 * time.Second},
		"held within the wait":     {nil, at(10 * time.Second), 42 * time.Second},
		"held after the wait":      {nil, at(5 * time.Minute), 332 * time.Second},
		"marked outlasts held":     {at(0), at(10 * time.Second), 122 * time.Second},
		"held outlasts the marked": {at(0), at(100 * time.Second), 132 * time.Second},
	} {
		if got, want := Due(start, tc.marked, tc.held, start), start.Add(tc.due); !got.Equal(want) {
			t.Errorf("%s: Due = %v, want %v", name, got, want)
		}
	}
}

// A stream that began to watch after a wait was over gives it the whole wait again, from then; one that began before it was over
// does not move it.
func TestDueOfAStreamThatBeganLater(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { m := start.Add(d); return &m }
	for name, tc := range map[string]struct {
		marked, held *time.Time
		since, due   time.Duration
	}{
		"plain, over":         {nil, nil, time.Hour, time.Hour + 32*time.Second},
		"plain, still on":     {nil, nil, 20 * time.Second, 32 * time.Second},
		"marked, over":        {at(10 * time.Second), nil, time.Hour, time.Hour + 122*time.Second},
		"marked, still on":    {at(10 * time.Second), nil, time.Minute, 132 * time.Second},
		"held, over":          {nil, at(10 * time.Second), time.Hour, time.Hour + 32*time.Second},
		"held, still on":      {nil, at(100 * time.Second), time.Minute, 132 * time.Second},
		"over at that moment": {nil, nil, 32 * time.Second, 64 * time.Second},
	} {
		if got, want := Due(start, tc.marked, tc.held, start.Add(tc.since)), start.Add(tc.due); !got.Equal(want) {
			t.Errorf("%s: Due = %v, want %v", name, got, want)
		}
	}
}
