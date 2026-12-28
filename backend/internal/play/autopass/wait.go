package autopass

import "time"

// The waits of an optional reaction, the web's AUTO_PASS_SECONDS and ROLLING_WAIT_SECONDS. The grace keeps the server from
// passing before an answer sent at the last moment arrives.
const wait, markedWait, grace = 30 * time.Second, 120 * time.Second, 2 * time.Second

// end is when the screens' count of a wait ends, as waitSecondsLeft of web/src/app/core/combat/wait-age.ts.
func end(start time.Time, marked *time.Time) time.Time {
	if marked == nil {
		return start.Add(wait)
	}
	if marked.After(start) {
		start = *marked
	}
	return start.Add(markedWait)
}

// Due is when a stream that watches since passes a wait nobody answered. held is the last time the master's page said that it
// still answers for the player, which holds the wait for 30 s more; nil for never. A wait already past at since ends as if it
// had started at since, so that after a time with nobody watching the screens have a wait again.
func Due(start time.Time, marked, held *time.Time, since time.Time) time.Time {
	due := end(start, marked)
	if held != nil && held.Add(wait).After(due) {
		due = held.Add(wait)
	}
	if due = due.Add(grace); !due.After(since) {
		return Due(since, marked, held, since)
	}
	return due
}
