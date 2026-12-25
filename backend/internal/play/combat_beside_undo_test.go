package play

import (
	"slices"
	"testing"
)

// Who stands beside whom without a map, under the undo property (combat_undo_snapshot_test.go).

func TestUndoOfAnAttackThatPutsTwoBeside(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	w := newUndoWatch(t, a)
	w.run(t, "a melee attack that puts its two ends beside each other", nil, func() {
		a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
		a.wantBeside(t, "after the attack", map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}})
	})
}

func TestUndoOfAMovementThatPartsThoseBeside(t *testing.T) {
	t.Parallel()
	a, e := besideAGoblinAndBrisa(t)
	w := newUndoWatch(t, a)
	w.run(t, "a movement away from the one beside", nil, func() {
		a.mustSpend(t, a.caio, e, "Toren", 5)
		a.wantBeside(t, "after the movement", map[string][]string{"Toren": {}})
	})
}

// leftByTheMastersList is what the undo of the attack leaves of the list written after it: the pairs of
// Toren and the Goblin and of Brisa and the Goblin, as each reader reads them.
var leftByTheMastersList = slices.Concat(
	deltaOf("+", "bia master", "combat.combatants[2].", `besideIds[0]=#`),
	deltaOf("+", "caio master", "combat.combatants[0].", `besideIds[0]=#`),
	deltaOf("+", "master", "combat.combatants[3].", `besideIds[0]=# | besideIds[1]=#`),
)

// The master's list written between an attack and its undo stays: nothing takes it back.
func TestUndoOfAnAttackWithTheMastersListAfterIt(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	w := newUndoWatch(t, a)
	w.run(t, "an attack and then the master's list", leftByTheMastersList, func() {
		a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
		a.mustBeside(t, e, "Goblin", "Toren", "Brisa")
	})
	a.wantBeside(t, "after the undo", map[string][]string{"Goblin": {"Toren", "Brisa"}})
}

// A conjured creature that falls leaves the combat: the undo brings it back beside whom it was.
func TestUndoOfDamageThatTakesACreatureBesideOutOfTheCombat(t *testing.T) {
	t.Parallel()
	a, e, wolf := conjured(t, wolfCreature)
	a.mustBeside(t, e, banditLabel, wolf)
	w := newUndoWatch(t, a)
	w.run(t, "damage that dismisses a creature beside the bandit", nil, func() {
		if _, err := a.adjustHP(t, e, wolf, damageHP(99)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints: %v", err)
		}
		a.wantBeside(t, "after the fall", map[string][]string{banditLabel: {}})
	})
	a.wantBeside(t, "after the undo", map[string][]string{banditLabel: {wolf}})
}
