package play

import "testing"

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
	a.mustDamage(t, a.caio, e, pending.GetId(), inAppDamage)
	w := newUndoWatch(t, a)
	w.run(t, "the hit applied", nil, func() {
		if _, err := a.settle(t, a.master, e, pending.GetId(), true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
	})
}
