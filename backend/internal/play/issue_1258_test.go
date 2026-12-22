package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// #1258: the master's casts past a spell's range are warned. These tests need the database (MEURPG_TEST_DATABASE_URL).

// rangeFight is the wizard at (1,5) of a map of 48 columns and Toren on column toCol of the same row.
func rangeFight(t *testing.T, toCol int32) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	a.useFlatMap(t, 48)
	e := a.wizardFight(t, false, map[string][2]int32{npcMage: {1, 5}, "Toren": {toCol, 5}, "Pensantus": {1, 7}, "Brisa": {1, 8}})
	return a, e
}

func TestIssue1258_TheMastersListedCastPastTheRangeIsWarned(t *testing.T) {
	t.Parallel()
	a, e := rangeFight(t, 21) // 100 ft
	a.wantWarnedUnspent(t, npcMage, "Hold Person at 100 ft", func() error {
		_, err := a.cast(t, a.master, e, npcMage, holdPerson, slotOfLevel(2), a.at(t, "Toren"), noCastRoll)
		return err
	})
}

func TestIssue1258_TheMastersAreaPointPastTheRangeIsWarned(t *testing.T) {
	t.Parallel()
	a, _ := rangeFight(t, 3)
	c := &cave{armed: a}
	a.wantWarnedUnspent(t, npcMage, "Fireball at 200 ft", func() error {
		_, err := c.castArea(t, a.master, npcMage, fireball, slotOfLevel(3), at(41, 5), nil)
		return err
	})
}

func TestIssue1258_TheMastersSpellAttackLinePastTheRangeIsWarned(t *testing.T) {
	t.Parallel()
	a, e := rangeFight(t, 31) // 150 ft
	a.wantWarnedUnspent(t, npcMage, "Fire Bolt at 150 ft", func() error {
		_, err := a.attack(t, a.master, e, npcMage, fireBolt, "Toren", twoD20(15)) // beyond the range: disadvantage
		return err
	})
}

func TestIssue1258_TheMastersMistyStepPastItsReachIsWarned(t *testing.T) {
	t.Parallel()
	a, _ := rangeFight(t, 20)
	a.put(t, npcMage, 10, 5)
	c := &cave{armed: a}
	a.wantWarnedUnspent(t, npcMage, "Misty Step 35 ft away", func() error {
		_, err := c.castArea(t, a.master, npcMage, mistyStep, slotOfLevel(2), nil, nil, func(r *playv1.CastSpellRequest) { r.Destination = at(3, 5) })
		return err
	})
}

// priestAndToren is the healing cave with an NPC cleric on (3,7) and Toren 30 ft east of it.
func priestAndToren(t *testing.T) (*cave, *charactersv1.Character) {
	t.Helper()
	c := healerCave(t)
	priest := c.clericNPC(t, "Irmã Lúcia")
	c.onStage(t, priest)
	c.standOn(t, priest, brisaSquare)
	c.standOn(t, c.toren, grid.Square{Col: 9, Row: 7})
	return c, priest
}

func (c *cave) wantTouchWarned(t *testing.T, caster *charactersv1.Character) {
	t.Helper()
	c.wantWarnedNoEvent(t, "Cure Wounds at 30 ft", func() error {
		_, err := c.castOut(t, c.master, caster, cureWounds, slotOfLevel(1), false, []*charactersv1.Character{c.toren})
		return err
	})
}

func TestIssue1258_TheMastersCastOutsideACombatPastTheReachIsWarned(t *testing.T) {
	t.Parallel()
	c, priest := priestAndToren(t)
	c.wantTouchWarned(t, priest)
}

func TestIssue1258_TheMastersCastForAPlayersClericPastTheReachIsWarned(t *testing.T) {
	t.Parallel()
	c := healerCave(t)
	c.standOn(t, c.bri, brisaSquare)
	c.standOn(t, c.toren, grid.Square{Col: 9, Row: 7})
	c.wantTouchWarned(t, c.bri)
}

// mortuaryReach puts the dead-to-be goblin 30 ft from Ilaria, who stands at (3,4), and from an NPC cleric at (15,4).
func mortuaryReach(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := newMortuary(t)
	priest := a.clericNPC(t, "Irmã Lúcia")
	a.h.roller.queue(1)
	if _, err := a.master.combat.AddCombatants(t.Context(), connect.NewRequest(&playv1.AddCombatantsRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), Participants: []*playv1.Participant{{CharacterId: priest.GetId()}},
	})); err != nil {
		t.Fatalf("AddCombatants() error = %v", err)
	}
	a.stand(t, map[string][2]int32{"Goblin": {9, 4}, "Irmã Lúcia": {15, 4}})
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(99)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	return a, e
}

func TestIssue1258_TheMastersRevivifyPastTheTouchIsWarned(t *testing.T) {
	t.Parallel()
	a, e := mortuaryReach(t)
	e = a.passTo(t, e, "Irmã Lúcia")
	a.wantWarnedUnspent(t, "Irmã Lúcia", "Revivify at 30 ft", func() error {
		_, err := a.castRevivify(t, a.master, e, "Irmã Lúcia", "Goblin")
		return err
	})
}

func TestIssue1258_APlayersRevivifyPastTheTouchIsStillRefused(t *testing.T) {
	t.Parallel()
	a, e := mortuaryReach(t)
	e = a.passTo(t, e, "Ilaria")
	_, err := a.castRevivify(t, a.ana, e, "Ilaria", "Goblin")
	wantCode(t, "a player's Revivify at 30 ft", err, connect.CodeFailedPrecondition)
	a.stand(t, map[string][2]int32{"Ilaria": {8, 4}}) // 5 ft from the goblin
	if _, err := a.castRevivify(t, a.ana, e, "Ilaria", "Goblin"); err != nil {
		t.Fatalf("a player's Revivify at 5 ft error = %v", err)
	}
}

func TestIssue1258_APlayersHoldPersonPastTheRangeIsStillRefused(t *testing.T) {
	t.Parallel()
	c := newCaveWith(t, 5, []string{holdPerson})
	e := c.passTo(t, c.fight(t), "Pensantus")
	c.aim(t, map[string][2]int32{"Pensantus": {1, 7}, "Toren": {21, 7}})
	_, err := c.cast(t, c.ana, e, "Pensantus", holdPerson, slotOfLevel(2), c.at(t, "Toren"), noCastRoll)
	wantEncounterBlocked(t, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH)
}

func TestIssue1258_WithoutAMapTheMastersCastsGoWithNoWarning(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.wizardFight(t, true, nil)
	a.mustCast(t, a.master, e, npcMage, holdPerson, slotOfLevel(2), a.at(t, "Toren"), noCastRoll)
}

func TestIssue1258_ATargetWithNoSquareGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := rangeFight(t, 3)
	a.h.roller.queue(1)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = bandit, 1, "Salteador", new(false)
	})
	a.mustCast(t, a.master, e, npcMage, holdPerson, slotOfLevel(2), a.at(t, "Salteador"), noCastRoll)
}

func TestIssue1258_ACastAtTheRangeGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := rangeFight(t, 13) // 60 ft
	a.mustCast(t, a.master, e, npcMage, holdPerson, slotOfLevel(2), a.at(t, "Toren"), noCastRoll)
}
