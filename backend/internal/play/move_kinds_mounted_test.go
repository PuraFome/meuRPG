package play

import (
	"testing"

	"google.golang.org/protobuf/proto"
)

// Where a mounted rider is: with a mount the reader sees, where it would stand off it; with a hidden mount, what its own
// row keeps. Nothing is written while it rides. These tests need the database (MEURPG_TEST_DATABASE_URL).

// riderRow is what the row of a combatant keeps of being in the air.
func (a *armed) riderRow(t *testing.T, label string) bool {
	t.Helper()
	var air bool
	if err := a.h.pool.QueryRow(t.Context(), `SELECT airborne FROM combatants WHERE id = $1`, a.id(t, label)).Scan(&air); err != nil {
		t.Fatalf("read where %s is: %v", label, err)
	}
	return air
}

// proneRider is Toren, walking 30 and flying 50, prone on the Ogro, which is on the ground, on Toren's turn.
func proneRider(t *testing.T) *cave {
	t.Helper()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.givenSpeeds(t, "Ogro", 40, 0)
	c.givenSpeeds(t, "Toren", 30, 50)
	c.sitOn(t, "Toren", "Ogro")
	c.execSQL(t, `UPDATE combatants SET conditions = ARRAY['condition:prone'] WHERE id = $1`, c.id(t, "Toren")) // no mount save
	return c
}

// A rider that flies, on a grounded mount the reader sees, is on the ground: it walks, crawls and stands up for half of
// its walking speed, whoever stands it up.
func TestARiderOnAVisibleGroundedMountReadsAndPaysAsOnTheGround(t *testing.T) {
	t.Parallel()
	for name, asMaster := range map[string]bool{"the player": false, "the master": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := proneRider(t)
			u := c.caio
			if asMaster {
				u = c.master
			}
			got := c.who(t, u, "Toren")
			if got.GetAirborne() || !got.GetCrawling() || got.GetSpeedDft() != 500 || got.GetMovementLeftDft() != 500 || got.GetStandUpCostDft() != 150 {
				t.Errorf("Toren = airborne %v, crawling %v, speed %d, left %d, stand up %d; want false, true, 500 and 500 (the most under any speed) and 150 (half the walking speed)",
					got.GetAirborne(), got.GetCrawling(), got.GetSpeedDft(), got.GetMovementLeftDft(), got.GetStandUpCostDft())
			}
			if _, err := c.standUp(t, u, c.get(t, c.master), "Toren"); err != nil {
				t.Fatalf("StandUp() error = %v", err)
			}
			wantUsed(t, c, 150)
			if !c.riderRow(t, "Toren") {
				t.Error("standing up wrote where the rider is")
			}
		})
	}
}

// On a hidden mount, the whole reply the rider's player reads and the cost of standing up are the same whether the mount
// is in the air or not.
func TestARiderOnAHiddenMountReadsNothingOfWhereTheMountIs(t *testing.T) {
	t.Parallel()
	for name, asMaster := range map[string]bool{"the player stands up": false, "the master stands it up": true} {
		for where, air := range map[string]bool{"mount on the ground": false, "mount in the air": true} {
			t.Run(name+", "+where, func(t *testing.T) {
				t.Parallel()
				c := proneRider(t)
				c.hide(t, "Ogro")
				c.givenSpeeds(t, "Ogro", 40, 60)
				c.setAirborne(t, "Ogro", false)
				before := c.get(t, c.caio)
				c.setAirborne(t, "Ogro", air)
				if after := c.get(t, c.caio); !proto.Equal(before, after) {
					t.Errorf("Toren's player reads %v, want what it read with the mount on the ground, %v", after, before)
				}
				u := c.caio
				if asMaster {
					u = c.master
				}
				if _, err := c.standUp(t, u, c.get(t, c.master), "Toren"); err != nil {
					t.Fatalf("StandUp() error = %v", err)
				}
				wantUsed(t, c, 250) // half of the fly speed: the row of the rider still says it is in the air
			})
		}
	}
}

// A rider that flies, thrown off a grounded mount, is on the ground. A fall has no undo.
func TestAFlyingRiderThrownOffAGroundedMountIsOnTheGround(t *testing.T) {
	t.Parallel()
	c := riddenCave(t)
	c.givenSpeeds(t, "Ogro", 40, 0)
	c.givenSpeeds(t, "Toren", 30, 60)
	c.askSave(t, "Toren", causePushed)
	c.mustRollSave(t, c.caio, "Toren", saveFace(2))
	if c.riderRow(t, "Toren") {
		t.Error("Toren was thrown into the air")
	}
}

// flierOnADismissedWolf has Toren, who flies, on a grounded summoned wolf whose spell then ends, taking the wolf away.
func flierOnADismissedWolf(t *testing.T) *armed {
	t.Helper()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET mounted_on_id = $1, grid_col = m.grid_col, grid_row = m.grid_row FROM combatants m WHERE m.id = $1 AND combatants.id = $2`,
		a.id(t, "Lobo atroz 1"), a.id(t, "Toren"))
	a.execSQL(t, `UPDATE combatants SET speed_fly_ft = 60, airborne = true WHERE id = $1`, a.id(t, "Toren"))
	if _, err := a.conditions(t, a.bia, e, "Sálvia", nil, false, true); err != nil {
		t.Fatalf("SetCombatantConditions(end the concentration) error = %v", err)
	}
	if a.riderRow(t, "Toren") {
		t.Fatal("Toren is in the air off a grounded mount")
	}
	return a
}

// A dismissed mount leaves its flying rider as the mount stood, and the undo gives the rider's own airborne back.
func TestTheUndoOfADismissedMountGivesAFlyingRiderItsOwnAirBack(t *testing.T) {
	t.Parallel()
	a := flierOnADismissedWolf(t)
	a.undoNewest(t)
	if !a.riderRow(t, "Toren") {
		t.Error("after the undo Toren's row is on the ground, want in the air")
	}
}

// An event that does not say where the rider was leaves its row as it is.
func TestTheUndoOfADismissalThatDoesNotSayWhereTheRiderWasLeavesTheRow(t *testing.T) {
	t.Parallel()
	a := flierOnADismissedWolf(t)
	tag, err := a.h.pool.Exec(t.Context(), `UPDATE session_events SET payload = jsonb_set(payload, '{unseated,0}', (payload->'unseated'->0) - 'air') WHERE payload ? 'unseated'`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("take air out of the event: %v, %d rows", err, tag.RowsAffected())
	}
	a.execSQL(t, `UPDATE combatants SET airborne = true WHERE id = $1`, a.id(t, "Toren"))
	a.undoNewest(t)
	if !a.riderRow(t, "Toren") {
		t.Error("the undo wrote where Toren is, want the row left in the air")
	}
}

// undoNewest is the master's undo of the last action of the log.
func (a *armed) undoNewest(t *testing.T) {
	t.Helper()
	e := a.get(t, a.master)
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
}

// Misty Step from a mount in the air puts the rider on the ground, not where the mount stands, and the undo gives back
// its own airborne.
func TestMistyStepFromAMountInTheAirPutsTheRiderOnTheGround(t *testing.T) {
	t.Parallel()
	c := mountedMisty(t)
	c.givenSpeeds(t, "Ogro", 40, 60)
	c.givenSpeeds(t, "Pensantus", 30, 60)
	if got := c.who(t, c.ana, "Pensantus"); !got.GetAirborne() || got.GetMountedOnId() == "" {
		t.Fatalf("premise: Pensantus = %v, want riding in the air", got)
	}
	if _, err := c.misty(t, c.ana, at(7, 7)); err != nil {
		t.Fatalf("CastSpell(Misty Step) from a mount error = %v", err)
	}
	off := c.who(t, c.ana, "Pensantus")
	if off.GetAirborne() || off.GetMountedOnId() != "" {
		t.Errorf("Pensantus = %v, want on the ground, off the mount", off)
	}
	c.undoLast(t)
	if !c.riderRow(t, "Pensantus") {
		t.Error("the undo did not give back Pensantus's own airborne")
	}
}
