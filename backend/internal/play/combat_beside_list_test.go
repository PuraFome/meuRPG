package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's list of who stands beside a combatant, what a fall takes off and
// what the undo gives back (RN-25).

func TestBeside_TheMastersListSetsReplacesAndEmpties(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	// Given out of order, read in the turn order.
	a.mustBeside(t, e, "Goblin", "Brisa", "Toren")
	a.wantBeside(t, "set", map[string][]string{"Goblin": {"Toren", "Brisa"}, "Toren": {"Goblin"}, "Brisa": {"Goblin"}})
	if got := a.newBesideOf(t, a.master, "Goblin"); len(got) != 0 {
		t.Errorf("beside_new_ids after the master's list = %v, want none", got)
	}
	a.mustBeside(t, e, "Goblin", "Pensantus")
	a.wantBeside(t, "replaced", map[string][]string{"Goblin": {"Pensantus"}, "Toren": {}, "Brisa": {}, "Pensantus": {"Goblin"}})
	key := func(r *playv1.SetCombatantCoverRequest) { r.IdempotencyKey = "0b3f2c6e-7a51-4d0e-9c4a-1f2e3d4c5b6a" }
	for _, when := range []string{"emptied", "the retry"} {
		before := a.events(t)
		if _, err := a.setBeside(t, a.master, e, "Goblin", key); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if when == "the retry" && a.events(t) != before {
			t.Errorf("the retry wrote %d events, want none", a.events(t)-before)
		}
		a.wantBeside(t, when, map[string][]string{"Goblin": {}, "Pensantus": {}})
	}
}

func TestBeside_TheListAllowedInSetup(t *testing.T) {
	t.Parallel()
	a := newBesideParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Goblin"}, theatre: true, setup: true,
	})
	a.mustBeside(t, e, "Goblin", "Toren")
	a.wantBeside(t, "in setup", map[string][]string{"Goblin": {"Toren"}, "Toren": {"Goblin"}})
}

func TestBeside_TheListRefusals(t *testing.T) {
	t.Parallel()
	a := newBesideParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Goblin", "Capitão Goblin"}, theatre: true,
	})
	if _, err := a.adjustHP(t, e, "Capitão Goblin", damageHP(100)); err != nil {
		t.Fatalf("drop the Capitão: %v", err)
	}
	invalid := connect.CodeInvalidArgument
	for name, tc := range map[string]struct {
		on     string
		beside []string
		edit   func(*playv1.SetCombatantCoverRequest)
		want   connect.Code
	}{
		"listed twice":       {on: "Toren", beside: []string{"Goblin", "Goblin"}, want: invalid},
		"itself":             {on: "Toren", beside: []string{"Toren"}, want: invalid},
		"its own side":       {on: "Toren", beside: []string{"Brisa"}, want: invalid},
		"a defeated one":     {on: "Toren", beside: []string{"Capitão Goblin"}, want: invalid},
		"not in the combat":  {on: "Toren", edit: func(r *playv1.SetCombatantCoverRequest) { r.BesideIds = []string{newKey()} }, want: connect.CodeNotFound},
		"ids without saying": {on: "Toren", beside: []string{"Goblin"}, edit: func(r *playv1.SetCombatantCoverRequest) { r.SetBeside = false }, want: invalid},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := a.setBeside(t, a.master, e, tc.on, tc.edit, tc.beside...)
			wantCode(t, name, err, tc.want)
		})
	}
}

// A player cannot write the list, and nobody writes it in an ended combat.
func TestBeside_TheListIsTheMastersInARunningCombat(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	_, err := a.setBeside(t, a.caio, e, "Toren", nil, "Goblin")
	wantCode(t, "a player's list", err, connect.CodePermissionDenied)
	a.mustBeside(t, e, "Toren", "Goblin")
	a.wantBeside(t, "the master's", map[string][]string{"Toren": {"Goblin"}})
	if _, err := a.master.combat.EndEncounter(t.Context(), connect.NewRequest(&playv1.EndEncounterRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("EndEncounter() error = %v", err)
	}
	_, err = a.setBeside(t, a.master, e, "Toren", nil)
	wantCode(t, "a list in an ended combat", err, connect.CodeFailedPrecondition)
}

// Only the list changed: the last action stays the one to undo and nobody reads a
// line about it. With the cover changed too, the cover is marked as today.
func TestBeside_TheListHasNoLogLine(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	a.mustAttack(t, a.caio, e, "Toren", longbowKey, "Goblin", d20(2))
	before := map[*user]int{}
	for _, u := range []*user{a.master, a.caio, a.ana} {
		before[u] = logLines(a.log(t, u, e))
	}
	attack := a.log(t, a.master, e).GetUndoableEventId()
	a.mustBeside(t, e, "Goblin", "Toren", "Brisa")
	a.wantBeside(t, "after the list", map[string][]string{"Goblin": {"Toren", "Brisa"}})
	for u, n := range before {
		if got := logLines(a.log(t, u, e)); got != n {
			t.Errorf("a viewer reads %d lines after the list, was %d", got, n)
		}
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != attack {
		t.Errorf("the undoable event = %q, want the attack %q", got, attack)
	}
	half := func(r *playv1.SetCombatantCoverRequest) { r.Cover = playv1.CoverDegree_COVER_DEGREE_HALF }
	if _, err := a.setBeside(t, a.master, e, "Goblin", half, "Pensantus"); err != nil {
		t.Fatalf("cover and list together: %v", err)
	}
	a.wantBeside(t, "cover and list", map[string][]string{"Goblin": {"Pensantus"}})
	if got := byLabel(t, a.get(t, a.master), "Goblin").GetCoverMark(); got != playv1.CoverDegree_COVER_DEGREE_HALF {
		t.Errorf("the Goblin's cover = %v, want half", got)
	}
}

func TestBeside_AFallTakesThePairsOff(t *testing.T) {
	t.Parallel()
	goblinByDamage := func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		a.land(t, e, a.hitFor(t, a.caio, e, "Toren", battleaxe, "Goblin").GetId())
		a.wantBeside(t, "with the Goblin at 0", map[string][]string{"Toren": {}, "Goblin": {}})
		if _, err := a.adjustHP(t, e, "Goblin", healHP(7)); err != nil {
			t.Fatalf("heal the Goblin: %v", err)
		}
	}
	goblinByMaster := func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		if _, err := a.adjustHP(t, e, "Goblin", damageHP(20)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints: %v", err)
		}
		a.wantBeside(t, "with the Goblin at 0", map[string][]string{"Toren": {}, "Goblin": {}})
		if _, err := a.adjustHP(t, e, "Goblin", healHP(7)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints: %v", err)
		}
	}
	torenByDamage := func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		a.correct(t, a.toren, hpIs(1))
		a.passTo(t, e, "Goblin")
		a.land(t, e, a.hitFor(t, a.master, e, "Goblin", sword, "Toren").GetId())
		if got := a.vitals(t, a.toren).GetHitPointsCurrent(); got != 0 {
			t.Fatalf("Toren has %d hit points, want 0", got)
		}
		a.wantBeside(t, "at 0 hit points", map[string][]string{"Toren": {}, "Goblin": {}})
		a.correct(t, a.toren, hpIs(5))
	}
	torenByCorrection := func(t *testing.T, a *armed, _ *playv1.Encounter) {
		t.Helper()
		a.correct(t, a.toren, hpIs(0))
		a.wantBeside(t, "at 0 hit points", map[string][]string{"Toren": {}, "Goblin": {}})
		a.correct(t, a.toren, hpIs(5))
	}
	for name, fall := range map[string]func(*testing.T, *armed, *playv1.Encounter){
		"a goblin by damage, healed":         goblinByDamage,
		"a goblin by the master, healed":     goblinByMaster,
		"a character by damage":              torenByDamage,
		"a character by the master's vitals": torenByCorrection,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := besideFight(t)
			a.mustBeside(t, e, "Goblin", "Toren")
			a.wantBeside(t, "the setup", map[string][]string{"Toren": {"Goblin"}})
			fall(t, a, e)
			want := map[string][]string{"Toren": {}, "Goblin": {}}
			if strings.HasPrefix(name, "a goblin") { // a creature that stands again is where it was
				want = map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}}
			}
			a.wantBeside(t, "after the fall and what follows it", want)
		})
	}
}

func TestBeside_TheUndoOfTheAttackTakesThePairOff(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
	a.wantBeside(t, "after the attack", map[string][]string{"Toren": {"Goblin"}})
	a.undoLast(t, e)
	a.wantBeside(t, "after the undo", map[string][]string{"Toren": {}, "Goblin": {}})
}

func TestBeside_TheUndoOfAMovementPutsThePairsBack(t *testing.T) {
	t.Parallel()
	a, e := besideAGoblinAndBrisa(t)
	a.mustSpend(t, a.caio, e, "Toren", 5)
	a.wantBeside(t, "after the movement", map[string][]string{"Toren": {}})
	a.undoLast(t, e)
	a.wantBeside(t, "after the undo", map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren", "Brisa"}})
}

// The master's list written after an attack holds when the attack is undone.
func TestBeside_TheUndoKeepsTheMastersList(t *testing.T) {
	t.Parallel()
	for name, list := range map[string][]string{"a longer list": {"Toren", "Brisa"}, "an empty list": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := besideFight(t)
			a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
			a.wantBeside(t, "after the attack", map[string][]string{"Goblin": {"Toren"}})
			a.mustBeside(t, e, "Goblin", list...)
			a.undoLast(t, e)
			if got := a.besideOf(t, a.master, "Goblin"); !slices.Equal(got, list) {
				t.Errorf("after the undo beside the Goblin = %v, want the master's %v", got, list)
			}
		})
	}
}

func TestBeside_ACreatureThatLeavesTakesItsPairs(t *testing.T) {
	t.Parallel()
	a, e := besideAGoblinAndBrisa(t)
	a.removeFromCombat(t, e, "Goblin")
	a.wantBeside(t, "after the removal", map[string][]string{"Toren": {}, "Brisa": {}})
}
