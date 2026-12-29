package play

import "testing"

// The master's "Desfazer" of a turn's end takes back a Recharge the next start rolled, and the next end rolls again.
func TestUndoTurnEnd_ARechargeRollGoesBack(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int{"recharged": 6, "not recharged": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, who := creatureFight(t, true, houndKey, false)
			a.spendByHand(t, who, spentRechargePrefix+fireBreath)
			a.h.roller.queue(face)
			e, err := a.endTurn(t, a.master, e, true)
			if err != nil {
				t.Fatalf("EndTurn() error = %v", err)
			}
			w := newUndoWatch(t, a)
			var before []string
			for range 12 {
				before = w.picture(t)
				a.mustEndTurn(t, a.master, e)
				if current(a.get(t, a.master)) == who {
					break
				}
			}
			a.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'recharge_rolled'`)
			a.h.roller.queue(face)
			theLastEndGoesBack(t, a, e, w, before)
			a.wantWritten(t, `SELECT count(*) - 1 FROM session_events WHERE kind = 'recharge_rolled'`)
		})
	}
}
