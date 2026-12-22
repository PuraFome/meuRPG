package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A creature grapples and shoves within its own melee reach (SRD 5.1, "Grappling": the target must be
// within your reach; a monster's reach is what its stat block says), so a giant octopus holds at 15 ft. A
// reach weapon in the hand does not lengthen it: the grapple uses a free hand, not the weapon. The arena's
// Toren stands at (3,3), and each square is 5 ft. These tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	octopusKey     = "monster:giant-octopus"
	longSnake      = "monster:giant-poisonous-snake" // a 10 ft reach
	longSnakeLabel = "Presa"
)

// arenaWithOwn is the arena with a creature of a player's that joined with its owner, which needs an initiative too.
func (a *armed) arenaWithOwn(t *testing.T, own string, p arenaPlan) *cx {
	t.Helper()
	p.setup = true
	c := a.arena(t, p)
	a.submitFaceKeepingTheD20(t, c.e, own, 5)
	c.e = a.begin(t, c.refresh(t))
	return c
}

// grappleByDC is the master's word that from holds victim, with the escape DC of an attack.
func (c *cx) grappleByDC(t *testing.T, from, victim string, dc int32) {
	t.Helper()
	c.advance(t, from)
	c.mustStart(t, c.master, func(r *playv1.StartContestRequest) {
		r.InitiatorId, r.TargetId, r.Purpose = c.id(t, from), c.id(t, victim), playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE
		r.Kind, r.EscapeDc, r.Roll = playv1.ContestKind_CONTEST_KIND_ESCAPE_DC, dc, nil
	})
}

// wantHold checks the victim is grappled by exactly one hold, of the grappler, with the DC the master reads.
func (c *cx) wantHold(t *testing.T, victim, grappler string, dc int32) {
	t.Helper()
	if !c.hasCondition(t, victim, condGrappled) {
		t.Fatalf("%s is not grappled", victim)
	}
	holds := c.state(t, c.master).GetGrapples()
	if len(holds) != 1 {
		t.Fatalf("holds = %v, want one on %s by %s", holds, victim, grappler)
	}
	if h := holds[0]; h.GetGrappledId() != c.id(t, victim) || h.GetGrapplerId() != c.id(t, grappler) || h.GetEscapeDc() != dc {
		t.Fatalf("hold = %v, want %s held by %s, DC %d", h, victim, grappler, dc)
	}
}

// wantFree checks the victim has neither the condition nor a hold.
func (c *cx) wantFree(t *testing.T, victim string) {
	t.Helper()
	if c.hasCondition(t, victim, condGrappled) {
		t.Errorf("%s is still grappled", victim)
	}
	if holds := c.state(t, c.master).GetGrapples(); len(holds) != 0 {
		t.Errorf("holds = %v, want none", holds)
	}
}

// The octopus' hold at 15 ft lasts, and ends when its victim is taken to 20 ft.
func TestNaturalReach_AHoldAtFifteenFeetLastsUntilTheVictimLeavesIt(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	c := a.arena(t, arenaPlan{monster: octopusKey, at: map[string][2]int32{"Hobgoblin": {6, 3}}})
	c.grappleByDC(t, c.hob, "Toren", 16)
	c.wantHold(t, "Toren", c.hob, 16)
	c.put(t, "Toren", 2, 3)
	c.wantFree(t, "Toren")
}

// A stat block's reach weapon is not the reach of a grapple: the bearded devil's glaive reaches 10 ft, and
// the hold it is given at that distance does not last.
func TestNaturalReach_AStatBlocksReachWeaponDoesNotCount(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	c := a.arena(t, arenaPlan{monster: "monster:bearded-devil", at: map[string][2]int32{"Hobgoblin": {5, 3}}})
	c.grappleByDC(t, c.hob, "Toren", 12)
	c.wantFree(t, "Toren")
}

// listedTargets are who the grapple or the shove of the actor may aim at, as u reads them.
func (c *cx) listedTargets(t *testing.T, u *user, actor string, kind playv1.ContestAttackOptionKind) []string {
	t.Helper()
	for _, o := range c.mustOptions(t, u, c.refresh(t), actor).GetContestAttackOptions() {
		if o.GetKind() != kind {
			continue
		}
		var ids []string
		for _, tg := range o.GetTargets() {
			ids = append(ids, tg.GetCombatantId())
		}
		return ids
	}
	t.Fatalf("%s has no %v option", actor, kind)
	return nil
}

// wantReach checks whether the actor may grapple or shove the Hobgoblin: listed and started, or left out
// and refused with 5 ft missing.
func (c *cx) wantReach(t *testing.T, u *user, actor string, kind playv1.ContestAttackOptionKind, purpose playv1.ContestPurpose, within bool) {
	t.Helper()
	listed := slices.Contains(c.listedTargets(t, u, actor, kind), c.id(t, c.hob))
	if listed != within {
		t.Errorf("the Hobgoblin is listed = %v, want %v", listed, within)
	}
	c.h.roller.queue(10)
	_, err := c.startContest(t, u, func(r *playv1.StartContestRequest) {
		r.InitiatorId, r.TargetId, r.Purpose = c.id(t, actor), c.id(t, c.hob), purpose
	})
	if within {
		if err != nil {
			t.Errorf("StartContest(%v) error = %v, want it started", purpose, err)
		}
		return
	}
	b := wantBlockedBy(t, "StartContest", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH)
	if b.GetMissingFt() != 5 {
		t.Errorf("missing_ft = %d, want 5", b.GetMissingFt())
	}
}

// contestCase is a grapple or a shove at a distance.
type contestCase struct {
	kind    playv1.ContestAttackOptionKind
	purpose playv1.ContestPurpose
	col     int32
	within  bool
}

// A player's creature with a 10 ft reach grapples and shoves at 10 ft, and not at 15 ft.
func TestNaturalReach_APlayersCreatureReachesAsItsStatBlockSays(t *testing.T) {
	t.Parallel()
	grapple := playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_GRAPPLE
	shove := playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_SHOVE
	g, s := playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE, playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE
	for name, tc := range map[string]contestCase{
		"grapple at 10 ft": {grapple, g, 6, true},
		"shove at 10 ft":   {shove, s, 6, true},
		"grapple at 15 ft": {grapple, g, 7, false},
		"shove at 15 ft":   {shove, s, 7, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			a.give(t, a.toren, longSnake, longSnakeLabel)
			c := a.arenaWithOwn(t, longSnakeLabel, arenaPlan{at: map[string][2]int32{longSnakeLabel: {tc.col, 3}, "Goblin": {12, 8}}})
			c.e = a.toTurnOf(t, c.e, longSnakeLabel)
			c.wantReach(t, a.caio, longSnakeLabel, tc.kind, tc.purpose, tc.within)
		})
	}
}

// Guard: a character with a glaive (a reach weapon) still grapples at 5 ft only.
func TestNaturalReach_ACharactersReachWeaponDoesNotCount(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		scores := &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, scores, []string{"equipment:glaive"}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{rapier}, nil)
	})
	c := a.arena(t, arenaPlan{at: map[string][2]int32{"Hobgoblin": {5, 3}}})
	c.wantReach(t, a.caio, "Toren", playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_GRAPPLE, playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE, false)
}

// A druid in the form of a giant octopus (tentacles: 15 ft, and they grapple) grapples at 10 ft.
func TestNaturalReach_AWildShapeFormReachesAsItsStatBlockSays(t *testing.T) {
	t.Parallel()
	a, e := shapedFight(t, 8, octopusKey, false, map[string][2]int32{"Sálvia": {3, 3}, banditLabel: {5, 3}, "Toren": {10, 8}, "Pensantus": {12, 8}, "Goblin": {15, 8}})
	a.h.roller.queue(10)
	_, err := a.bia.contests.StartContest(t.Context(), connect.NewRequest(&playv1.StartContestRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), Roll: rollIn(),
		InitiatorId: a.id(t, "Sálvia"), TargetId: a.id(t, banditLabel), Purpose: playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE,
	}))
	if err != nil {
		t.Fatalf("StartContest(grapple at 10 ft) error = %v, want it started", err)
	}
}
