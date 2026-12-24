package play

import "testing"

// A rider thrown off a defeated mount into a space one square wide lands squeezed, by the rule of a landing, and prone.
func TestSqueezeAFallOfARiderOfADefeatedMountLeavesItProne(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	c.steed(t)
	c.mustMount(t, c.caio, "Toren", "Ogro")
	c.execSQL(t, `UPDATE combatants SET size = CASE WHEN id = $1 THEN 'huge' ELSE 'large' END WHERE id IN ($1, $2)`, c.id(t, "Ogro"), c.id(t, "Toren"))
	c.mustMove(t, c.master, "Ogro", 16, 2)
	var floor onlyFloor
	for row := 2; row <= 4; row++ {
		for col := 16; col <= 19; col++ {
			floor = append(floor, walkSq(col, row))
		}
	}
	c.h.svc.terrain = floor
	e := c.get(t, c.master)
	c.execSQL(t, `UPDATE combatants SET reaction_used = true, reaction_kind = 'opportunity', reaction_round = $2 WHERE id = $1`, c.id(t, "Toren"), e.GetRound())
	if _, err := c.adjustHP(t, e, "Ogro", damageHP(500)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if got := c.who(t, c.master, "Toren"); !got.GetSqueezed() || !hasCondition(c.get(t, c.master), t, "Toren", "condition:prone") {
		t.Errorf("Toren squeezed %v with %v; want squeezed and prone", got.GetSqueezed(), got.GetConditions())
	}
}

// A character of two squares by two that drops to 0 hit points falls prone over its whole space.
func TestSpaceACharacterOfFourSquaresAtZeroHitPointsFallsProne(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.spaceFight(t)
	r.execSQL(t, `UPDATE combatants SET size = 'large' WHERE id = $1`, r.id(t, "Toren"))
	r.correct(t, r.toren, hpIs(0))
	if got := r.who(t, r.master, "Toren"); got.GetSpaceSquares() != 2 || !hasCondition(r.get(t, r.master), t, "Toren", "condition:prone") {
		t.Errorf("Toren is %d squares wide with %v; want 2 and prone", got.GetSpaceSquares(), got.GetConditions())
	}
}
