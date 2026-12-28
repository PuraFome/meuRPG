package play

import (
	"testing"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// passReadied passes the readied window: by the server's own pass (alone), else by the master's "Deixar passar".
func (a *armed) passReadied(t *testing.T, e *playv1.Encounter, windowID string, alone bool) {
	t.Helper()
	if !alone {
		a.mustAnswer(t, a.master, e, windowID, passAnswer)
		return
	}
	clock := passing(a.h)
	stream := a.joined(t, a.bia)
	elapse(a.h, 32*time.Second, clock.next(t, 32*time.Second))
	sawChange(t, stream)
}

// A READIED window the server passes by itself is a pass that came alone (#1091): the server records it in the window's
// outcome and tells it on the closed event to the master and the readier's player, nobody else. The master's own pass is not.
func TestAReadiedPassByTheServerIsRecordedAsAlone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		alone bool
	}{{"the server's pass", true}, {"the master's own tap", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkReadiedPassAlone(t, tc.alone)
		})
	}
}

// checkReadiedPassAlone passes a readied window, by the server or by the master, and checks what is recorded and told.
func checkReadiedPassAlone(t *testing.T, alone bool) {
	t.Helper()
	a := newArmed(t)
	e := a.readyThenPass(t, nil)
	w := a.mustFire(t, e, "Toren")
	master := listen(t, a.h, a.campaignID, a.master.id, true)
	caio := listen(t, a.h, a.campaignID, a.caio.id, false)
	ana := listen(t, a.h, a.campaignID, a.ana.id, false)
	a.passReadied(t, e, w.GetId(), alone)
	var recorded int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM reaction_windows WHERE id = $1 AND (outcome->>'alone') IS NOT DISTINCT FROM $2`, w.GetId(), map[bool]*string{true: new("true"), false: nil}[alone]).Scan(&recorded); err != nil || recorded != 1 {
		t.Errorf("the window's outcome alone = %v: rows %d, err %v", alone, recorded, err)
	}
	for who, s := range map[string]heardBy{"the master": master, "the readier's player": caio} {
		closed := closedHeard(t, a.h, s)
		if len(closed) != 1 || closed[0].GetWindowId() != w.GetId() || closed[0].GetPassedAlone() != alone {
			t.Errorf("%s heard %v, want one closed event of the window with passed_alone=%v", who, closed, alone)
		}
	}
	if closed := closedHeard(t, a.h, ana); len(closed) != 0 {
		t.Errorf("a third player heard a window closed: %v", closed)
	}
}

// closedHeard is the closed windows among what s heard.
func closedHeard(t *testing.T, h *harness, s heardBy) (closed []*playv1.WatchGameSessionResponse_ReactionWindowClosed) {
	t.Helper()
	for _, ev := range s.heard(t, h) {
		if c := ev.GetReactionWindowClosed(); c != nil {
			closed = append(closed, c)
		}
	}
	return closed
}

// The pass of the reactor's own player is recorded and told as not alone.
func TestAReadiedPassByThePlayerIsNotAlone(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.readyThenPass(t, nil)
	w := a.mustFire(t, e, "Toren")
	caio := listen(t, a.h, a.campaignID, a.caio.id, false)
	a.mustAnswer(t, a.caio, e, w.GetId(), passAnswer)
	var alone int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM reaction_windows WHERE id = $1 AND (outcome->>'alone') IS NOT NULL`, w.GetId()).Scan(&alone); err != nil || alone != 0 {
		t.Errorf("the window's outcome has alone set: rows %d, err %v", alone, err)
	}
	var closed int
	for _, ev := range caio.heard(t, a.h) {
		if c := ev.GetReactionWindowClosed(); c != nil {
			closed++
			if c.GetPassedAlone() {
				t.Errorf("the player's pass was told as passed alone: %v", c)
			}
		}
	}
	if closed != 1 {
		t.Errorf("the player heard %d closed events, want 1", closed)
	}
}
