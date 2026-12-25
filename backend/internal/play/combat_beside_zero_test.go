package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who drops to 0 hit points is read in one place: a character that drops loses its pairs, an undo says no fall of its own,
// and a creature of the master's keeps its pairs out of the count while it is defeated.

// newBesideMender is Toren, and Brisa who can heal him, against the Goblin without a map, with Brisa's turn first.
func newBesideMender(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.bri = a.bia.castingHero(t, a.campaignID, "Brisa", classLevel("class:cleric", 3, "subclass:life"),
			abilities(10, 16, 14, 16, 8), []string{sacredFlame}, nil, []string{healingWord}, "")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Brisa": 20, "Toren": 10}, reveal: []string{"Goblin"}, theatre: true,
	})
	return a, e
}

// healToren has Brisa cast Healing Word on Toren; the heal lands when roll is called.
func (a *armed) healToren(t *testing.T, e *playv1.Encounter) (roll func()) {
	t.Helper()
	a.h.roller.queue(4)
	a.mustCast(t, a.bia, e, "Brisa", healingWord, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
	id := a.firstPending(t)
	return func() { a.mustDamage(t, a.bia, e, id, inAppDamage) }
}

func TestUndoOfAHealOnAMarkedCharacterAtZeroPutsThePairsBack(t *testing.T) {
	t.Parallel()
	a, e := newBesideMender(t)
	a.correct(t, a.toren, hpIs(0))
	a.mustBeside(t, e, "Goblin", "Toren")
	roll := a.healToren(t, e)
	w := newUndoWatch(t, a)
	w.run(t, "a heal of a character at 0 the master put beside the goblin", nil, roll)
	a.wantBeside(t, "after the undo", map[string][]string{"Goblin": {"Toren"}})
}

func TestUndoOfAHealAndThenOfTheBlowPutsThePairsBack(t *testing.T) {
	t.Parallel()
	a, e := newBesideMender(t)
	a.correct(t, a.toren, hpIs(1))
	a.mustBeside(t, e, "Goblin", "Toren")
	a.h.roller.queue(1, 3)
	a.mustCast(t, a.bia, e, "Brisa", sacredFlame, nil, a.at(t, "Toren"), noCastRoll)
	id := a.firstPending(t)
	a.mustDamage(t, a.bia, e, id, inAppDamage)
	if _, err := a.settle(t, a.master, e, id, true); err != nil {
		t.Fatalf("apply the flame: %v", err)
	}
	a.wantBeside(t, "with Toren at 0", map[string][]string{"Goblin": {}})
	a.healToren(t, e)()
	for range 8 {
		if a.vitals(t, a.toren).GetHitPointsCurrent() == 1 {
			break
		}
		if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
			t.Fatalf("UndoLastAction() error = %v", err)
		}
	}
	a.wantBeside(t, "after the undo of the heal and of the blow", map[string][]string{"Goblin": {"Toren"}})
}

func TestBeside_ACharacterDroppedBySettlingAStartOfTurnDamageLosesItsPairs(t *testing.T) {
	t.Parallel()
	a, e := newBesideMender(t)
	a.correct(t, a.toren, hpIs(1))
	a.mustBeside(t, e, "Goblin", "Toren")
	a.mustAddEffect(t, e, "effect:web-fire", []string{"Toren"}, nil)
	a.h.roller.queue(4, 4)
	e = a.turnOf(t, "Toren")
	a.settlePending(t, e, a.firstPending(t))
	if got := a.vitals(t, a.toren).GetHitPointsCurrent(); got != 0 {
		t.Fatalf("Toren has %d hit points after the effect's damage was settled, want 0", got)
	}
	a.wantBeside(t, "after the damage was settled", map[string][]string{"Goblin": {}})
}

func TestBeside_ATrapsDamageThatDropsACharacterLosesItsPairs(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, newCave(t))
	p := r.trap(t, "Poço", 14, 9, manualTrap, pit("2d6"))
	r.place(t, r.toren.GetId(), 14, 9)
	r.correct(t, r.toren, hpIs(1))
	if _, err := r.fireByHand(t, p, r.toren.GetId()); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	e := r.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: r.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Brisa": 15, "Toren": 10, "Pensantus": 5}, reveal: []string{"Goblin"}, theatre: true,
	})
	r.mustBeside(t, e, "Goblin", "Toren")
	r.applyOnlyTrapDamage(t, new(int32(5)))
	r.wantBeside(t, "after the trap's damage", map[string][]string{"Goblin": {}})
}

// The fall of one already prone, which adds no condition, takes the pairs all the same.
func TestBeside_TheCorrectionOfAProneCharacterToZeroTakesItsPairs(t *testing.T) {
	t.Parallel()
	a, e := newBesideMender(t)
	a.setConditions(t, e, "Toren", proneC)
	a.mustBeside(t, e, "Goblin", "Toren")
	a.correct(t, a.toren, hpIs(0))
	a.correct(t, a.toren, hpIs(5))
	a.wantBeside(t, "after the fall and the heal", map[string][]string{"Goblin": {}})
}

// A creature of the master's at 0 is out of the count; nobody moved it, so it stands again where it was.
func TestBeside_ACreatureThatStandsAgainIsWhereItWas(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	a.mustBeside(t, e, "Goblin", "Toren")
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(999)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.wantBeside(t, "with the Goblin at 0", map[string][]string{"Toren": {}})
	a.heal(t, e, "Goblin")
	a.wantBeside(t, "after it stands again", map[string][]string{"Toren": {"Goblin"}})
}

// A pair whose two sides became one counts for no roll, as the options already say.
func TestBeside_APairOfOneSideIsNotBesideForTheRoll(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	a.mustBeside(t, e, "Goblin", "Pensantus")
	if _, err := a.master.combat.SetCombatantSide(t.Context(), connect.NewRequest(&playv1.SetCombatantSideRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY,
	})); err != nil {
		t.Fatalf("SetCombatantSide() error = %v", err)
	}
	e = a.passTo(t, e, "Pensantus")
	_, err := a.attack(t, a.ana, e, "Pensantus", fireBolt, "Goblin", far(farBeside, d20(10)))
	wantCode(t, "a player's beside of an ally", err, connect.CodePermissionDenied)
}

func TestBeside_TheListOfAnotherLeavesADefeatedCreatureWhereItWas(t *testing.T) {
	t.Parallel()
	a := newBesideParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Goblin", "Capitão Goblin"}, theatre: true,
	})
	a.mustBeside(t, e, "Toren", "Goblin")
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(999)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustBeside(t, e, "Toren", "Capitão Goblin")
	a.heal(t, e, "Goblin")
	a.wantBeside(t, "after the Goblin stands again", map[string][]string{"Goblin": {"Toren"}, "Capitão Goblin": {"Toren"}})
}
