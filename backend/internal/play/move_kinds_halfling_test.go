package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Halfling Nimbleness (SRD 5.1): a halfling moves through the space of a creature
// larger than itself, hostile or not, and cannot end its move there. Brisa is the
// Small halfling of the cave. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// nimbleCave is the cave with mover on (4,7), its turn, and blocker on (6,7) as
// an enemy. Toren, and Brisa when she is not the mover, step out of the row.
func nimbleCave(t *testing.T, mover, blocker string) *cave {
	t.Helper()
	c := newCave(t)
	e := c.fight(t)
	c.mustMove(t, c.master, "Toren", 2, 8)
	if mover != "Brisa" {
		c.mustMove(t, c.master, "Brisa", 1, 7)
		c.mustMove(t, c.master, mover, 4, 7)
	}
	if blocker != "Toren" {
		c.mustMove(t, c.master, blocker, 6, 7)
		c.side(t, blocker, playv1.CombatantSide_COMBATANT_SIDE_ENEMY)
	} else {
		c.mustMove(t, c.master, "Toren", 6, 7)
	}
	c.passTo(t, e, mover)
	return c
}

func nimbleOptions(t *testing.T, c *cave, u *user, label string) *playv1.GetMoveOptionsResponse {
	t.Helper()
	opts, err := c.options(t, u, label)
	if err != nil {
		t.Fatalf("GetMoveOptions(%s) error = %v", label, err)
	}
	return opts
}

func refusalAt(o *playv1.GetMoveOptionsResponse, col, row int32) playv1.MoveRefusal {
	for _, r := range o.GetRefused() {
		if r.GetCol() == col && r.GetRow() == row {
			return r.GetReason()
		}
	}
	return playv1.MoveRefusal_MOVE_REFUSAL_UNSPECIFIED
}

// Red: through a hostile Medium creature, with the preview and the move at the
// same cost (the crossed space costs 5 ft more).
func TestAHalflingMovesThroughAHostileMediumCreature(t *testing.T) {
	t.Parallel()
	c := nimbleCave(t, "Brisa", "Escudeiro")
	r := reachableAt(nimbleOptions(t, c, c.bia, "Brisa"), 7, 7)
	if r == nil || r.GetCostDft() != 200 {
		t.Fatalf("(7,7), past the enemy, = %v, want it reachable at 200", r)
	}
	c.mustMove(t, c.bia, "Brisa", 7, 7)
	got := c.rideRowOf(t, "Brisa")
	if got.Col != 7 || got.Row != 7 || got.UsedDft != r.GetCostDft() {
		t.Errorf("Brisa = %+v, want (7,7) with %d spent", got, r.GetCostDft())
	}
}

// Control: she cannot end in the creature's square.
func TestAHalflingDoesNotEndInTheSquareOfALargerCreature(t *testing.T) {
	t.Parallel()
	c := nimbleCave(t, "Brisa", "Escudeiro")
	if got := refusalAt(nimbleOptions(t, c, c.bia, "Brisa"), 6, 7); got != playv1.MoveRefusal_MOVE_REFUSAL_OCCUPIED {
		t.Errorf("the preview of the enemy's square = %v, want OCCUPIED", got)
	}
	_, err := c.move(t, c.bia, "Brisa", 6, 7)
	wantBlockedBy(t, "ending on the enemy", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED)
}

// Control: a hostile creature of her own size or smaller still stops her.
func TestAHalflingIsStoppedByAHostileCreatureNotLargerThanSheIs(t *testing.T) {
	t.Parallel()
	for _, size := range []string{"small", "tiny"} {
		t.Run(size, func(t *testing.T) {
			t.Parallel()
			c := nimbleCave(t, "Brisa", "Goblin 1")
			c.execSQL(t, `UPDATE combatants SET size = $2 WHERE id = $1`, c.id(t, "Goblin 1"), size)
			if got := refusalAt(nimbleOptions(t, c, c.bia, "Brisa"), 7, 7); got != playv1.MoveRefusal_MOVE_REFUSAL_ENEMY {
				t.Errorf("the preview past a %s enemy = %v, want ENEMY", size, got)
			}
			_, err := c.move(t, c.bia, "Brisa", 7, 7)
			wantBlockedBy(t, "through a "+size+" enemy", err, reasonEnemy)
		})
	}
}

// Control: a Small creature that is not a halfling (Pensantus, a gnome) is still
// stopped by a hostile Medium one.
func TestASmallCreatureWithoutTheTraitIsStoppedByAHostileMediumOne(t *testing.T) {
	t.Parallel()
	c := nimbleCave(t, "Pensantus", "Escudeiro")
	_, err := c.move(t, c.ana, "Pensantus", 7, 7)
	wantBlockedBy(t, "a gnome through a Medium enemy", err, reasonEnemy)
}

// Control: passing an ally is unchanged.
func TestAHalflingStillPassesAnAlly(t *testing.T) {
	t.Parallel()
	c := nimbleCave(t, "Brisa", "Toren")
	c.mustMove(t, c.bia, "Brisa", 7, 7)
	if got := c.rideRowOf(t, "Brisa"); got.Col != 7 || got.UsedDft != 200 {
		t.Errorf("Brisa = %+v, want (7,7) with 200 spent", got)
	}
}

// Red: an enemy the players do not see is larger than her, so her move goes
// through it: it is not cut short, and no sentence names an enemy. The master,
// who sees it, is offered the same square.
func TestAHalflingPassesAHiddenLargerEnemyWithoutBeingToldOfIt(t *testing.T) {
	t.Parallel()
	c := nimbleCave(t, "Brisa", "Escudeiro")
	c.hide(t, "Escudeiro")
	if r := reachableAt(nimbleOptions(t, c, c.master, "Brisa"), 7, 7); r == nil || r.GetCostDft() != 200 {
		t.Errorf("the master's preview of (7,7) = %v, want it reachable at 200", r)
	}
	res, err := c.frozenMove(t, c.bia, "Brisa", 7, 7)
	if err != nil {
		t.Fatalf("the move through the hidden creature = %v, want it made", err)
	}
	if got := c.rideRowOf(t, "Brisa"); res.GetStoppedEarly() || got.Col != 7 || got.Row != 7 {
		t.Errorf("Brisa = %+v (stopped early %v), want her on (7,7)", got, res.GetStoppedEarly())
	}
}
