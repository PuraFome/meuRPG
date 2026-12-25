package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A teleport takes the caster's pairs off in a combat without a map (RN-25). Misty
// Step needs no square there.

// newTeleportParty has Pensantus, a wizard of the 5th level, with Misty Step and a
// ranged cantrip.
func newTeleportParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			nil, []string{fireBolt}, []string{mistyStep}, []string{mistyStep})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8},
			[]string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
}

// teleportFight is Pensantus on turn, beside the Goblin by the master's list.
func teleportFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newTeleportParty(t)
	e := a.theatreThree(t)
	e = a.passTo(t, e, "Pensantus")
	a.mustBeside(t, e, "Goblin", "Pensantus")
	return a, e
}

func (a *armed) mustMisty(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	a.mustCast(t, a.ana, e, "Pensantus", mistyStep, slotOfLevel(2), nil, noCastRoll)
}

// wantFireBolt checks the mode of Pensantus's Fire Bolt on the Goblin.
func (a *armed) wantFireBolt(t *testing.T, e *playv1.Encounter, when string, want playv1.RollMode, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	tg := targetOf(a.mustOptions(t, a.ana, e, "Pensantus"), fireBolt, "Goblin")
	wantMode(t, when, tg.GetRollMode(), tg, want, kinds...)
}

func TestBeside_ATeleportTakesTheCastersPairsOff(t *testing.T) {
	t.Parallel()
	a, e := teleportFight(t)
	if got := a.besideOf(t, a.ana, "Pensantus"); !slices.Equal(got, []string{"Goblin"}) {
		t.Errorf("Pensantus's player reads beside her %v before the cast, want the Goblin", got)
	}
	a.wantFireBolt(t, e, "before the cast", rolledDisadvantage, sourceHostile)
	a.mustMisty(t, e)
	a.wantBeside(t, "after the cast", map[string][]string{"Pensantus": {}, "Goblin": {}})
	if got := a.besideOf(t, a.ana, "Pensantus"); len(got) != 0 {
		t.Errorf("Pensantus's player reads beside her %v after the cast, want nobody", got)
	}
	a.wantFireBolt(t, e, "after the cast", rolledNormal)
	a.h.roller.queue(8)
	roll := a.mustAttack(t, a.ana, e, "Pensantus", fireBolt, "Goblin", inAppRoll).GetRoll()
	wantMode(t, "the roll", roll.GetMode(), roll, rolledNormal)
}

func TestBeside_TheUndoOfATeleportPutsThePairsBack(t *testing.T) {
	t.Parallel()
	a, e := teleportFight(t)
	a.mustMisty(t, e)
	a.wantBeside(t, "after the cast", map[string][]string{"Pensantus": {}, "Goblin": {}})
	a.undoLast(t, e)
	a.wantBeside(t, "after the undo", map[string][]string{"Pensantus": {"Goblin"}, "Goblin": {"Pensantus"}})
	a.wantFireBolt(t, e, "after the undo", rolledDisadvantage, sourceHostile)
}

// A Misty Step that waits for a Counterspell, or is countered, takes nothing off;
// the one let through does.
func TestBeside_ATeleportThatWaitsOrIsCountered(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answer func(*playv1.AnswerReactionRequest)
		want   []string
	}{
		"countered":   {answer: useAnswer(3), want: []string{"Pensantus"}},
		"let through": {answer: passAnswer, want: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newTeleportParty(t)
			e := a.monsterSetup(t, true)
			a.h.roller.queue(1)
			a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count, r.Hidden = mageKey, 1, new(bool) })
			a.begin(t, a.get(t, a.master))
			e = a.passTo(t, e, "Pensantus")
			a.mustBeside(t, e, "Mago", "Pensantus")
			a.wantBeside(t, "the setup", map[string][]string{"Mago": {"Pensantus"}})
			a.mustMisty(t, e)
			w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
			if w == nil {
				t.Fatal("no Counterspell window for the Misty Step")
			}
			a.wantBeside(t, "while the cast waits", map[string][]string{"Mago": {"Pensantus"}})
			a.mustAnswer(t, a.master, e, w.GetId(), tc.answer)
			a.wantBeside(t, "after the answer", map[string][]string{"Mago": tc.want})
		})
	}
}

func TestBeside_ATeleportingRiderLeavesTheMountsPairs(t *testing.T) {
	t.Parallel()
	a := newTeleportParty(t)
	e := a.monsterSetup(t, true)
	a.h.roller.queue(1)
	added := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Hidden = "monster:warhorse", 1, new(bool)
	})
	a.begin(t, a.get(t, a.master))
	horse := byLabelID(t, a.get(t, a.master), added.GetCombatantIds()[0])
	c := &cave{armed: a}
	c.mustMark(t, horse, "controlled")
	c.side(t, horse, playv1.CombatantSide_COMBATANT_SIDE_PARTY)
	e = a.passTo(t, e, "Pensantus")
	// MountCombatant needs a map, so the riding is written in the rows.
	c.ride(t, "Pensantus", horse)
	a.mustBeside(t, e, "Goblin", "Pensantus", horse)
	a.wantBeside(t, "the setup", map[string][]string{"Pensantus": {"Goblin"}, horse: {"Goblin"}})
	a.mustMisty(t, e)
	a.wantBeside(t, "after the cast", map[string][]string{"Pensantus": {}, horse: {"Goblin"}, "Goblin": {horse}})
}

// Taking and leaving a beast form keeps the pairs: the creature stands where it
// stood.
func TestBeside_ABeastFormKeepsThePairs(t *testing.T) {
	t.Parallel()
	a, e := shapedFight(t, 5, "", true, nil)
	a.mustBeside(t, e, banditLabel, "Sálvia")
	want := map[string][]string{"Sálvia": {banditLabel}, banditLabel: {"Sálvia"}}
	a.wantBeside(t, "the setup", want)
	a.mustAssume(t, a.bia, a.druid(), wolfCreature)
	a.wantBeside(t, "in the form", want)
	a.mustLeave(t, a.bia, a.druid())
	a.wantBeside(t, "out of the form", want)
}
