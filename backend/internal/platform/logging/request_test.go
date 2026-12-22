package logging

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"
)

func attrValues(attrs []slog.Attr) map[string]any {
	out := map[string]any{}
	for _, a := range attrs {
		out[a.Key] = a.Value.Any()
	}
	return out
}

// Two waits that overlap are timed once, a wait still open when the line is written counts up to then, and nothing
// recorded afterwards changes the numbers.
func TestDBTimeIsTheTimeAWaitWasOpen(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := WithRequest(context.Background(), "id", "")
		MarkUnary(ctx)
		step := func() { time.Sleep(10 * time.Millisecond) }

		first := StartDBWait(ctx, 1)
		step()
		second := StartDBWait(ctx, 2)
		step()
		first()
		step()
		second()
		step() // no wait is open
		last := StartDBWait(ctx, 1)
		step()
		got := attrValues(CloseRequest(ctx))
		step()
		last()
		if StartDBWait(ctx, 1) != nil {
			t.Error("a wait after the line counts")
		}
		AddTxRetry(ctx)

		for _, attrs := range []map[string]any{got, attrValues(CloseRequest(ctx))} {
			if attrs["db_ms"] != 40.0 || attrs["db_queries"] != int64(4) || attrs["tx_retries"] != int64(0) {
				t.Errorf("attrs = %v, want 40 ms, 4 queries, no retry", attrs)
			}
		}
	})
}

func TestOutcomeWithoutARequestCountsNowhere(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	SetOutcome(ctx, "ok", "")
	AddTxRetry(ctx)
	if StartDBWait(ctx, 1) != nil || CloseRequest(ctx) != nil {
		t.Error("a context with no request recorded something")
	}
}
