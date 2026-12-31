package play

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A creature that leaves the combat while a second bard decides about its cut roll, with no question asked of it, takes the roll
// with it: the first bard's line stops waiting, the second window closes, and the fight goes on (RN-31).

// wantBardLines checks the Cutting Words lines of the bard among all the reaction lines u reads are just want.
func wantBardLines(t *testing.T, what, bard, want string, lines []string) {
	t.Helper()
	got := slices.DeleteFunc(lines, func(l string) bool { return !strings.HasPrefix(l, bard+cutWords) })
	if len(got) != 1 || got[0] != want {
		t.Errorf("%s reads %q of %s, want [%q]", what, got, bard, want)
	}
}

// runRollerLeft has the roller leave and checks the master's line stops waiting, for a fresh read and in the delta, what the players
// read, and that the wait ends by the number of held_roll_dropped events the road writes. The reaction lines of other events are
// not looked at.
func (fc *forgottenCut) runRollerLeft(t *testing.T, drops int) {
	t.Helper()
	waiting, _ := fc.lines()
	wantBardLines(t, "the master", fc.bard, waiting, fc.a.cutLinesOf(t, fc.a.master, fc.e))
	held := fc.a.log(t, fc.a.master, fc.e).GetLastSeq()

	fc.forget(t)

	wantBardLines(t, "the master", fc.bard, fc.after, fc.a.cutLinesOf(t, fc.a.master, fc.e))
	wantBardLines(t, "the master's delta", fc.bard, fc.after, reactionTexts(fc.a.since(t, fc.a.master, fc.e, held)))
	for who, u := range fc.players {
		wantBardLines(t, who, fc.bard, fc.playersAfter, fc.a.cutLinesOf(t, u, fc.e))
	}
	if n := fc.dropEvents(t); n != drops {
		t.Errorf("%d held_roll_dropped events, want %d", n, drops)
	}
}

// wolfCutOnce is the attack of a dire wolf that Sálvia conjured, cut by the first of two enemy bards, with the second's window open.
func wolfCutOnce(t *testing.T) (*forgottenCut, string) {
	t.Helper()
	var bardo, trova *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, scores16(), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 2, scores16(), []string{battleaxe}, nil)
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, nil, nil, nil,
			[]string{conjureAnimals})
		bardo, trova = enemyBard(t, a, "Bardo"), enemyBard(t, a, "Trova")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: trova.GetId()}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{3, 2, 1},
		players: map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12}, reveal: []string{"Bardo", "Trova", "Goblin"},
		at: map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Sálvia": {6, 7}, "Bardo": {6, 3}, "Trova": {6, 2}},
	})
	e = a.toSalvia(t, e)
	if _, err := a.summonWolves(t, a.bia, e, 12); err != nil {
		t.Fatalf("summonWolves() error = %v", err)
	}
	a.stand(t, map[string][2]int32{"Lobo atroz 1": {3, 4}})
	e = a.mustEndTurn(t, a.bia, e)
	a.mustAttack(t, a.bia, e, "Lobo atroz 1", direWolfBite, "Goblin", twoD20(10))
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window for the wolf: %v", a.windows(t, a.master))
	}
	a.mustAnswer(t, a.master, e, w.GetId(), typedAnswer(5))
	if second := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS); second == nil || second.GetReactorLabel() == w.GetReactorLabel() {
		t.Fatalf("the window after the first cut = %v, want the second bard's", second)
	}
	if n := len(a.listHeldRolls(t, a.bia)); n != 0 {
		t.Fatalf("the wolf's questions = %d, want none", n)
	}
	wolf := byLabel(t, a.get(t, a.master), "Lobo atroz 1").GetCreatureId()
	bard := w.GetReactorLabel()
	players := readers{"Pensantus's player": a.ana, "Toren's player": a.caio, "Sálvia's player": a.bia}
	// The roller's name goes with its combatant, when the combatant goes.
	return &forgottenCut{
		a: a, e: e, players: players, bard: bard, roller: "Lobo atroz 1",
		after: bard + cutWords + "d6 (5) subtraído do ataque.", playersAfter: bard + cutWords + "o ataque diminuiu.",
	}, wolf
}

func TestACreatureThatLeavesEndsTheCutLinesOfItsRoll(t *testing.T) {
	t.Parallel()
	for _, road := range []struct {
		name  string
		leave func(t *testing.T, fc *forgottenCut, wolf string)
		// kept says the log still knows the wolf's name: the combatant stays, hidden, or the removal's event keeps it.
		kept bool
		// drops are the held_roll_dropped events that end the wait.
		drops int
	}{
		{"its owner sends it away", func(t *testing.T, fc *forgottenCut, wolf string) {
			t.Helper()
			fc.a.dismissCreatureAs(t, fc.a.bia, wolf)
		}, false, 1},
		{"the master removes it from the combat", func(t *testing.T, fc *forgottenCut, _ string) {
			t.Helper()
			fc.a.removeFromCombat(t, fc.e, "Lobo atroz 1")
		}, true, 1},
		{"the summoner's concentration ends", func(t *testing.T, fc *forgottenCut, _ string) {
			t.Helper()
			dismissWolves(t, fc.a, fc.e)
		}, true, 1},
	} {
		t.Run(road.name, func(t *testing.T) {
			t.Parallel()
			fc, wolf := wolfCutOnce(t)
			fc.forget = func(t *testing.T) { t.Helper(); road.leave(t, fc, wolf) }
			if road.kept {
				fc.after = fc.bard + cutWords + "d6 (5) subtraído do ataque de " + fc.roller + "."
				fc.playersAfter = fc.bard + cutWords + "o ataque de " + fc.roller + " diminuiu."
			}
			fc.runRollerLeft(t, road.drops)
			if w := fc.a.windowOf(t, fc.a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS); w != nil {
				t.Errorf("the second bard's window is still open: %v", w)
			}
			wantMasterPassesTheTurn(t, fc.a, fc.e)
		})
	}
}
