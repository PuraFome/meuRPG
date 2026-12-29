package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a turn's end makes the readied action the next start lost ready again.
func TestUndoTurnEnd_ALostReadiedActionIsReadyAgain(t *testing.T) {
	t.Parallel()
	for name, ready := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter){
		"an attack": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustReady(t, a.caio, a.readyAttack(t, e))
		},
		"an attack of a hidden creature": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustReady(t, a.caio, a.readyAttack(t, e))
			a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, "Toren"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := turnsFight(t)
			ready(t, a, e)
			e = a.passTo(t, e, "Goblin")
			w := newUndoWatch(t, a)
			before := w.picture(t)
			a.mustEndTurn(t, a.master, e)
			a.wantWritten(t, `SELECT count(*) FROM readied_actions WHERE status = 'lost'`)
			theLastEndGoesBack(t, a, e, w, before)
		})
	}
}

func TestUndoTurnEnd_ALostReadiedSpellIsHeldAgain(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", magicMissileSpell, 1, ""))
	w := newUndoWatch(t, a)
	var before []string
	for range 12 {
		before = w.picture(t)
		a.mustEndTurn(t, a.master, e)
		if current(a.get(t, a.master)) == "Pensantus" {
			break
		}
	}
	a.wantWritten(t, `SELECT count(*) FROM readied_actions WHERE status = 'lost'`)
	theLastEndGoesBack(t, a, e, w, before)
}
