package play

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The undo of an attack puts the grip back, takes the offer of a hit with no damage, and a swarm's half comes back with
// the hit points. These tests need the database (MEURPG_TEST_DATABASE_URL).

func TestUndoFigure_AGripChoice(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:hobgoblin", false)
	key := a.keyOfLine(t, e, who, hobgoblinLongsword, "Espada longa")
	w := newUndoWatch(t, a)
	w.run(t, "a miss with two hands", nil, func() { a.mustAttack(t, a.master, e, who, key, "Toren", withFigure(1, figureTwo)) })
}

func TestUndoFigure_AHitWithNoDamage(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:roper", false)
	w := newUndoWatch(t, a)
	w.run(t, "a tendril's hit", nil, func() { a.mustAttack(t, a.master, e, who, roperTendril, "Toren", d20(20)) })
}

func TestUndoFigure_AHitThatCrossesASwarmsHalf(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:swarm-of-rats", false)
	e, err := a.adjustHP(t, e, who, damageHP(11)) // 13 of 24
	if err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	e = a.passTo(t, e, "Toren")
	pending := a.mustAttack(t, a.caio, e, "Toren", battleaxe, who, d20(19)).GetPendingDamage()
	key := a.keyOfLine(t, e, who, swarmBites, "Mordidas")
	inForce := func() rulesv1.DamageFigureKind {
		return figureLine(a.mustOptions(t, a.master, a.get(t, a.master), who), key, "").GetFigureInForce().GetKind()
	}
	w := newUndoWatch(t, a)
	// The damage of an in-app roll on an NPC is applied by the roll itself.
	w.run(t, "the hit applied", nil, func() {
		a.mustDamage(t, a.caio, e, pending.GetId(), inAppDamage)
		if got := inForce(); got != figureHalf {
			t.Fatalf("in force after the hit = %v, want the half", got)
		}
	})
	if got := inForce(); got != rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_UNSPECIFIED {
		t.Errorf("in force after the undo = %v, want the first", got)
	}
}
