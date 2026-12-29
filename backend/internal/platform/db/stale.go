package db

import (
	"context"
	"errors"
	"time"
)

// StaleBound is the bound the app gives RetryStale: how long a write keeps trying while what it read keeps going stale.
const StaleBound = 5 * time.Second

// The waits of RetryStale double from the first to the longest, each jittered as runTx's are.
const (
	firstStaleWait   = 10 * time.Millisecond
	longestStaleWait = 250 * time.Millisecond
)

// RetryStale runs try, and again for as long as it fails with stale: what try read before its transaction no longer stands.
// The first refusal once bound has passed since the call is returned as try gave it: a wait that crosses the bound has one try more. It waits between tries, holding nothing,
// so try must have closed its transaction when it returns. The end of ctx stops a wait, and ctx's error is returned alone.
func RetryStale(ctx context.Context, bound time.Duration, stale error, try func() error) error {
	deadline := time.Now().Add(bound)
	for wait := firstStaleWait; ; wait = min(2*wait, longestStaleWait) {
		err := try()
		if !errors.Is(err, stale) || !time.Now().Before(deadline) {
			return err
		}
		select {
		case <-time.After(jittered(wait)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
