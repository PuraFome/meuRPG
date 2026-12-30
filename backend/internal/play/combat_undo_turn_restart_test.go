package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The turns the master started again when nobody was on turn go back: nobody is on turn after the undo.
func TestUndoTurnEnd_TheTurnsStartedAgainGoBack(t *testing.T) {
	t.Parallel()
	for name, forget := range map[string]bool{"who was on turn is still named": false, "nobody is named": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			e := a.threeAndAGoblin(t)
			a.mustEndTurnRaw(t, e)
			a.execSQL(t, `UPDATE combatants SET reaction_used = true WHERE id = $1`, a.id(t, "Toren"))
			a.orphan(t)
			if forget {
				a.execSQL(t, `UPDATE encounters SET current_combatant_id = NULL`)
			}
			newUndoWatch(t, a).run(t, "the turns started again", nil, func() {
				a.mustEndTurnRaw(t, e)
				if got := labelOnTurn(a.get(t, a.master)); got != "Toren" {
					t.Fatalf("on turn after the restart = %q, want Toren", got)
				}
			})
			a.wantWritten(t, `SELECT 1 - count(*) FROM combatants WHERE turn_state = 'acting'`)
		})
	}
}

// An area's mark of who it caught names the turn of its caster, and keeps it when the end of a later round goes back.
func TestUndoTurnEnd_AMarkOfTheRoundsFirstTurnStays(t *testing.T) {
	t.Parallel()
	c := entangleCave(t)
	c.entangleFight(t)
	c.h.roller.queue(20)
	c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(18, 3), nil)
	c.wantWritten(t, `SELECT count(*) FROM spell_zones WHERE hit_marks <> '{}'::JSONB`)
	e := c.get(t, c.master)
	for e.GetRound() == 1 {
		w := newUndoWatch(t, c.armed)
		before := w.picture(t)
		c.mustEndTurnRaw(t, e)
		if e = c.get(t, c.master); e.GetRound() == 2 {
			theLastEndGoesBack(t, c.armed, e, w, before)
		}
	}
}

// The held attack of two enemy bards' dice goes with the end: its undo has the lines of both wait for the roll again.
func TestUndoTurnEnd_TheLinesOfACutRollWaitAgain(t *testing.T) {
	t.Parallel()
	tb := enemyBards(t)
	tb.a.mustAttack(t, tb.a.caio, tb.e, "Pipo", battleaxe, "Bardo", d20(1))
	tb.cut(t, tb.a.master, typedAnswer(5))
	bard := tb.cut(t, tb.a.master, typedAnswer(3))
	waiting := bard + cutWords + "d6 (3) subtraído do ataque de Pipo (aguardando a rolagem)."
	newUndoWatch(t, tb.a).run(t, "the end that dropped the roll", nil, func() {
		tb.a.mustEndTurnRaw(t, tb.e)
		tb.wantLine(t, "the master", tb.a.master, bard, bard+cutWords+"d6 (3) subtraído do ataque de Pipo.")
	})
	tb.wantLine(t, "the master", tb.a.master, bard, waiting)
	if e := tb.a.windowOf(t, tb.a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS); e != nil {
		t.Errorf("a bard's question is open again: %v", e)
	}
}
