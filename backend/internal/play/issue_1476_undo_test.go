package play

import "testing"

// #1476: an undo that gives back the conditions an ended hold took gives the hold back too. These tests need the
// database (MEURPG_TEST_DATABASE_URL).

func TestIssue1476_UndoingWhatEndedAHoldThatRestrainsGivesTheHoldBack(t *testing.T) {
	t.Parallel()
	// Each case prepares the fight and returns the undoable action that ends the hold.
	for name, prepare := range map[string]func(t *testing.T, c *cx) func(){
		"the condition taken off by hand": func(t *testing.T, c *cx) func() {
			t.Helper()
			return func() { c.setConditions(t, c.refresh(t), "Toren") }
		},
		"the grappler taken to 0 by the master": func(t *testing.T, c *cx) func() {
			t.Helper()
			return func() {
				if _, err := c.adjustHP(t, c.refresh(t), c.hob, damageHP(99)); err != nil {
					t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
				}
			}
		},
		"the grappler taken to 0 by a hit": func(t *testing.T, c *cx) func() {
			t.Helper()
			e := c.advance(t, "Toren")
			c.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, c.id(t, c.hob))
			c.h.roller.queue(19, 19) // restrained: two d20
			hit := c.mustAttack(t, c.caio, e, "Toren", battleaxe, c.hob, inAppRoll)
			return func() { c.mustDamage(t, c.caio, e, hit.GetPendingDamage().GetId(), typedDamage(5)) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := constricted(t)
			end := prepare(t, c)
			w := newUndoWatch(t, c.armed)
			w.run(t, name, nil, func() {
				end()
				c.wantGrip(t, name, "Toren", false, false)
			})
			c.wantGrip(t, "the undo", "Toren", true, true)
			c.wantHold(t, "Toren", c.hob, 14)
		})
	}
}
