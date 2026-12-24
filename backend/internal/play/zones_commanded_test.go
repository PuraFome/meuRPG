package play

import (
	"fmt"
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The areas spells keep, with a creature its owner's bonus action commands (#874): it has no turn, so its part ends with
// its owner's, and the area it moves by hand costs the same bonus action as the command. These tests need the database
// (MEURPG_TEST_DATABASE_URL). The fixture is cannon_fixture_test.go's.

const cannonName = "Canhão"

// areaFight is the fight of the cannon, on a map with the cannon at (11,3), or without one.
type areaFight struct {
	*ordered
	cv *cave
}

// newAreaFight starts the fight; ownerLast puts Pensantus at the end of the order.
func newAreaFight(t *testing.T, theatre, ownerLast bool) *areaFight {
	t.Helper()
	f := newCannoneers(t)
	f.summonBefore(t)
	p := f.cannonPlan(theatre)
	if ownerLast {
		p.players[cannonOwner], p.npcRolls = 1, []int{18}
	}
	c := &ordered{cannoneers: f, e: f.start(t, p)}
	if !theatre {
		f.putCannon(t, cannonStartCol, cannonStartLine)
	}
	return &areaFight{ordered: c, cv: &cave{armed: f.armed}}
}

// sphereBeside has Toren cast Flaming Sphere beside the cannon: at (12,3), or listing it near.
func (a *areaFight) sphereBeside(t *testing.T, theatre bool) {
	t.Helper()
	a.passTo(t, a.get(t, a.master), "Toren")
	if theatre {
		a.cv.castListed(t, a.caio, "Toren", flamingSphereKey, 2, cannonName)
		return
	}
	a.cv.mustCastArea(t, a.caio, "Toren", flamingSphereKey, slotOfLevel(2), at(cannonStartCol+1, cannonStartLine), nil)
}

// handSphere makes the sphere the owner's, who moves it with the bonus action that commands the cannon.
func (a *areaFight) handSphere(t *testing.T) {
	t.Helper()
	a.execSQL(t, `UPDATE spell_zones SET owner_id = $1 WHERE spell_key = $2`, a.id(t, cannonOwner), flamingSphereKey)
}

// endTurnWithDice ends the turn on course, with the dice a catch of the cannon rolls queued.
func (a *areaFight) endTurnWithDice(t *testing.T) {
	t.Helper()
	a.h.roller.queue(5, 3, 3)
	a.cv.endTurnNow(t, a.master)
}

// wantCaught fails unless the zone of the spell caught the cannon for these reasons, in order.
func (a *areaFight) wantCaught(t *testing.T, when, spell string, reasons ...string) {
	t.Helper()
	var got []string
	for _, en := range a.cv.catchLines(t, a.master, spell) {
		if slices.Contains(en.GetEffect().GetTargetLabels(), cannonName) {
			got = append(got, en.GetEffect().GetReason())
		}
	}
	slices.Reverse(got) // the log reads latest first
	if !slices.Equal(got, reasons) {
		t.Errorf("%s: the cannon was caught for %v, want %v", when, got, reasons)
	}
}

// The end of its owner's turn is the end of its part: the sphere asks it once then, and not at the next creature's end. The
// mark is of the turn that ran, also when the order wraps with it.
func TestACommandedCreatureIsCaughtAsItsOwnersTurnEnds(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ theatre, last bool }{
		"on a map":                      {},
		"on a map, its owner last":      {last: true},
		"without a map":                 {theatre: true},
		"without a map, its owner last": {theatre: true, last: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAreaFight(t, tc.theatre, tc.last)
			a.sphereBeside(t, tc.theatre)
			a.passTo(t, a.get(t, a.master), cannonOwner)
			a.wantCaught(t, "before the owner's turn ends", flamingSphereKey)
			round := a.get(t, a.master).GetRound()
			a.endTurnWithDice(t)
			a.wantCaught(t, "as the owner's turn ends", flamingSphereKey, "zone_end")
			if tc.last {
				if got := a.get(t, a.master).GetRound(); got != round+1 {
					t.Fatalf("round = %d, want %d: the owner is not last", got, round+1)
				}
			}
			a.wantMark(t, fmt.Sprintf("%d:%s:end", round, a.id(t, cannonOwner)))
			a.endTurnWithDice(t)
			a.wantCaught(t, "as the next creature's turn ends", flamingSphereKey, "zone_end")
		})
	}
}

// wantMark fails unless the sphere marks the catch of the cannon so.
func (a *areaFight) wantMark(t *testing.T, want string) {
	t.Helper()
	var mark string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT hit_marks ->> $1 FROM spell_zones WHERE spell_key = $2`,
		a.cannonOf(t, a.master).GetId(), flamingSphereKey).Scan(&mark); err != nil {
		t.Fatalf("read the mark: %v", err)
	}
	if mark != want {
		t.Errorf("mark = %q, want %q", mark, want)
	}
}

// With its owner dead its part ends as the order passes the owner's place, here first in the order: the sphere asks it
// then, once, and the catch is of the round that begins.
func TestACommandedCreatureOfADeadOwnerIsCaughtInTheRoundItsPlaceIsPassed(t *testing.T) {
	t.Parallel()
	for name, theatre := range map[string]bool{"on a map": false, "without a map": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAreaFight(t, theatre, false)
			a.sphereBeside(t, theatre)
			a.killOwner(t)
			a.passTo(t, a.get(t, a.master), "Goblin") // the last of the order
			a.wantCaught(t, "before the place is passed", flamingSphereKey)
			e := a.get(t, a.master)
			a.endTurnWithDice(t)
			if got := a.get(t, a.master).GetRound(); got != e.GetRound()+1 {
				t.Fatalf("round = %d, want %d: the goblin is not last", got, e.GetRound()+1)
			}
			a.wantCaught(t, "as the place is passed", flamingSphereKey, "zone_end")
			a.wantMark(t, fmt.Sprintf("%d:%s:end", e.GetRound()+1, e.GetCurrentCombatantId()))
			a.endTurnWithDice(t)
			a.wantCaught(t, "as the next turn ends", flamingSphereKey, "zone_end")
		})
	}
}

// Its turn starts with its owner's: Moonbeam asks it then, once, and nothing more as the turn ends.
func TestACommandedCreatureIsCaughtAsItsOwnersTurnStarts(t *testing.T) {
	t.Parallel()
	for name, theatre := range map[string]bool{"on a map": false, "without a map": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAreaFight(t, theatre, false)
			a.passTo(t, a.get(t, a.master), "Toren")
			if theatre {
				a.cv.castListed(t, a.caio, "Toren", moonbeamKey, 2, cannonName)
			} else {
				a.cv.mustCastArea(t, a.caio, "Toren", moonbeamKey, slotOfLevel(2), at(cannonStartCol, cannonStartLine), nil)
			}
			a.passTo(t, a.get(t, a.master), "Goblin")
			a.wantCaught(t, "before the owner's turn", moonbeamKey)
			a.h.roller.queue(5, 5, 5, 5, 5, 5)
			a.cv.endTurnNow(t, a.master)
			a.wantCaught(t, "as the owner's turn starts", moonbeamKey, "zone_start")
			a.cv.endTurnNow(t, a.master)
			a.wantCaught(t, "as the owner's turn ends", moonbeamKey, "zone_start")
		})
	}
}

// Grease asks the creature under it as it is cast, and again as its part ends.
func TestACommandedCreatureInGrease(t *testing.T) {
	t.Parallel()
	a := newAreaFight(t, false, false)
	a.cv.mustMove(t, a.master, cannonOwner, 9, 1) // the owner stays out of the grease
	a.passTo(t, a.get(t, a.master), "Sálvia")
	a.h.roller.queue(5, 5, 5, 5)
	a.cv.mustCastArea(t, a.bia, "Sálvia", greaseKey, slotOfLevel(1), at(cannonStartCol, cannonStartLine), nil)
	a.wantCaught(t, "at the cast", greaseKey, "zone_cast")
	a.passTo(t, a.get(t, a.master), cannonOwner)
	a.endTurnWithDice(t)
	a.wantCaught(t, "as the owner's turn ends", greaseKey, "zone_cast", "zone_end")
	a.endTurnWithDice(t)
	a.wantCaught(t, "as the next creature's turn ends", greaseKey, "zone_cast", "zone_end")
}

// A ram and then the end of its part are two catches, as for any creature.
func TestARammedCommandedCreatureIsAskedAgainAsItsPartEnds(t *testing.T) {
	t.Parallel()
	a := newAreaFight(t, false, false)
	a.sphereBeside(t, false)
	a.handSphere(t)
	a.passTo(t, a.get(t, a.master), cannonOwner)
	a.h.roller.queue(5, 3, 3)
	a.cv.mustMoveSphere(t, a.ana, cannonStartCol, cannonStartLine)
	a.wantCaught(t, "the ram", flamingSphereKey, "zone_ram")
	a.endTurnWithDice(t)
	a.wantCaught(t, "the end of its part", flamingSphereKey, "zone_ram", "zone_end")
}

// ownersSphere is the fight on the owner's turn, with the sphere the owner's.
func ownersSphere(t *testing.T) *areaFight {
	t.Helper()
	a := newAreaFight(t, false, false)
	a.sphereBeside(t, false)
	a.handSphere(t)
	a.passTo(t, a.get(t, a.master), cannonOwner)
	return a
}

// wantMoveBlocked fails unless the owner reads this reason against the move of the sphere.
func (a *areaFight) wantMoveBlocked(t *testing.T, when string, want playv1.EncounterBlockedReason) {
	t.Helper()
	z := a.cv.oneZone(t, a.ana, flamingSphereKey)
	if !z.GetMoveOffered() || z.GetMoveBlocked() != want {
		t.Errorf("%s: move offered %v, blocked %v; want true, %v", when, z.GetMoveOffered(), z.GetMoveBlocked(), want)
	}
}

// The sphere moved: the bonus action is spent, and the command is refused until the move is undone.
func TestAMovedSphereLeavesNoBonusActionToCommand(t *testing.T) {
	t.Parallel()
	a := ownersSphere(t)
	a.cv.mustMoveSphere(t, a.ana, cannonStartCol+1, cannonStartLine+1)
	wantBlockedBy(t, "the walk after the sphere", a.walk(t, a.ana, cannonStartCol, cannonStartLine+1), blockedBonus)
	if shot, text := a.optionCodes(t, a.ana); shot != codeBonus || text != codeBonus {
		t.Errorf("options after the sphere = %v, %v; want %v", shot, text, codeBonus)
	}
	a.wantOneWarning(t, masterActs(t, a.ordered)["the action of text"](nil), []playv1.MasterRule{ruleBonusUsed}, false)

	a.cv.undoLast(t)
	a.wantCommand(t, "the move undone", false, false)
	a.mustWalk(t, cannonStartCol, cannonStartLine+1)
	a.wantCommand(t, "commanded after the undo", true, true)
}

// The creature commanded: the sphere's move is offered and blocked, the master is warned once, and the undo of the command
// gives the move back.
func TestACommandLeavesNoBonusActionToMoveTheSphere(t *testing.T) {
	t.Parallel()
	a := ownersSphere(t)
	a.wantMoveBlocked(t, "before the command", playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED)
	a.mustWalk(t, cannonStartCol, cannonStartLine+1)
	a.wantMoveBlocked(t, "after the command", usedBonus)
	_, err := a.cv.moveSphere(t, a.ana, cannonStartCol+1, cannonStartLine+1)
	wantBlockedBy(t, "the sphere after the command", err, usedBonus)
	_, err = a.cv.moveSphere(t, a.master, cannonStartCol+1, cannonStartLine+1, byCaster())
	wantMasterWarned(t, "MoveSpellZone by_caster", err, brk(ruleBonusUsed, 0, ""))

	a.cv.undoLast(t)
	a.wantMoveBlocked(t, "the command undone", playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED)
	a.cv.mustMoveSphere(t, a.ana, cannonStartCol+1, cannonStartLine+1)
}
