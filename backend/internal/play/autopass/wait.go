package autopass

import "time"

// The waits of an optional reaction, the web's AUTO_PASS_SECONDS and ROLLING_WAIT_SECONDS.
const (
	wait       = 30 * time.Second
	markedWait = 120 * time.Second
	// grace keeps the server from passing before an answer sent at the last moment arrives.
	grace = 2 * time.Second
)

// End is when the screens' count of a wait ends: 30 s from start or, once the reactor's die, map or choice is marked,
// 120 s from the later of the mark and start (waitSecondsLeft, web/src/app/core/combat/wait-age.ts).
func End(start time.Time, marked *time.Time) time.Time {
	if marked == nil {
		return start.Add(wait)
	}
	if marked.After(start) {
		start = *marked
	}
	return start.Add(markedWait)
}

// Due is when the server passes a wait nobody answered: the grace after End.
func Due(start time.Time, marked *time.Time) time.Time { return End(start, marked).Add(grace) }

// The retry of a failed look: it doubles from the first delay up to the last, which then holds.
const (
	firstRetry = 5 * time.Second
	lastRetry  = time.Minute
	doublings  = 4 // the first retry that would pass lastRetry
)

// retryDelay is how long to wait after a failed look that followed this many failed ones.
func retryDelay(failures int) time.Duration {
	if failures >= doublings {
		return lastRetry
	}
	return firstRetry << failures
}
