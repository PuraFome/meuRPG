package play

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// wantReplaced checks that a stream ended because a newer one of the same user
// replaced it: `unavailable`, with the reason that says so.
func wantReplaced(t *testing.T, call string, err error) {
	t.Helper()
	wantCode(t, call, err, connect.CodeUnavailable)
	ce, ok := errors.AsType[*connect.Error](err)
	if !ok {
		t.Fatalf("%s error = %v, want a Connect error", call, err)
	}
	for _, d := range ce.Details() {
		if msg, derr := d.Value(); derr == nil {
			if b, ok := msg.(*playv1.GameSessionBlocked); ok &&
				b.GetReason() == playv1.GameSessionBlockedReason_GAME_SESSION_BLOCKED_REASON_STREAM_REPLACED {
				return
			}
		}
	}
	t.Errorf("%s error = %v, want a GameSessionBlocked detail with STREAM_REPLACED", call, err)
}

func TestWatchGameSessionReplacedStreamSaysWhy(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	master := h.newUser("Mestre")
	campaign := h.newCampaign(master, "Mirathel")
	master.start(t, campaign)

	streams := make([]*watcher, 0, 4)
	for range 4 {
		w := master.watch(t, campaign)
		w.ready(t)
		streams = append(streams, w)
	}
	master.watch(t, campaign).ready(t)
	wantReplaced(t, "the oldest of five streams", streams[0].end(t))
}

func TestWatchTableScreenReplacedStreamSaysWhy(t *testing.T) {
	t.Parallel()
	a, _ := armedWithClock(t)
	a.h.svc.hub.SetMaxPerUser(1)
	oldest := a.watchScreen(t, a.master)
	oldest.ready(t)
	a.watchScreen(t, a.master).ready(t)
	wantReplaced(t, "the oldest TV stream", oldest.end(t))
}
