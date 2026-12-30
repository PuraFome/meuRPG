package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What is read of who left a running fight (#1662, RN-10): Encounter.left_characters and CombatLogEntry.left_with.

// leftWith are the creature names of each line that says somebody left, as u.
func (a *armed) leftWith(t *testing.T, u *user, e *playv1.Encounter) [][]string {
	t.Helper()
	var out [][]string
	for _, r := range a.log(t, u, e).GetRounds() {
		for _, entry := range r.GetEntries() {
			if entry.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT {
				out = append(out, entry.GetLeftWith())
			}
		}
	}
	return out
}

// screenLeft are the table screen's lines that say somebody left.
func (a *armed) screenLeft(t *testing.T) []string {
	t.Helper()
	res, err := a.master.screen.GetTableScreen(t.Context(), connect.NewRequest(&playv1.GetTableScreenRequest{CampaignId: a.campaignID}))
	if err != nil {
		t.Fatalf("GetTableScreen() error = %v", err)
	}
	return slices.DeleteFunc(slices.Clone(res.Msg.GetStage().GetCombat().GetLog()), func(line string) bool { return !strings.Contains(line, "saiu do combate") })
}

// wantLeft checks the left_characters u reads: each want is a character's label followed by its creatures' names.
func (a *armed) wantLeft(t *testing.T, u *user, when string, want ...[]string) {
	t.Helper()
	var got [][]string
	for _, l := range a.get(t, u).GetLeftCharacters() {
		if l.GetCharacterId() == "" {
			t.Errorf("%s: a left character has no id", when)
		}
		got = append(got, append([]string{l.GetLabel()}, l.GetCreatures()...))
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("%s: left_characters = %q, want %q", when, got, want)
	}
}

func TestLeftLineNamesTheCreatures(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	a.mustCastSummon(t, a.ana, a.pens, animateDead, slotOfLevel(4), 0, []string{"monster:skeleton", "monster:skeleton", "monster:skeleton"})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1}, reveal: []string{"Goblin"},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Sálvia": 1, "Esqueleto 1": 2}, // the casting rolls one initiative
		at: map[string][2]int32{
			"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Sálvia": {6, 6},
			"Esqueleto 1": {5, 3}, "Esqueleto 2": {5, 4}, "Esqueleto 3": {5, 5},
		},
	})
	names := slices.DeleteFunc(labels(e), func(l string) bool { return !strings.HasPrefix(l, "Esqueleto") })
	if len(names) != 3 {
		t.Fatalf("combatants = %v, want three skeletons", labels(e))
	}
	e = a.mustRemove(t, e, "Pensantus")
	for who, u := range map[string]*user{"the master": a.master, "its player": a.ana, "another player": a.caio} {
		if got := a.leftWith(t, u, e); len(got) != 1 || !slices.Equal(got[0], names) {
			t.Errorf("%s reads left_with %q, want one line with %q", who, got, names)
		}
	}
	want := "Pensantus saiu do combate, com " + names[0] + ", " + names[1] + " e " + names[2]
	if got := a.screenLeft(t); !slices.Equal(got, []string{want}) {
		t.Errorf("the table screen reads %q, want %q", got, want)
	}
	left := append([]string{"Pensantus"}, names...)
	a.wantLeft(t, a.master, "the master", left)
	a.wantLeft(t, a.ana, "its player", left)
	a.wantLeft(t, a.caio, "another player")

	// An event written before has the character and no list: the line and the list stand without the creatures.
	a.execSQL(t, `UPDATE session_events SET payload = payload - 'left_with' WHERE kind = 'combatant_removed'`)
	if got := a.leftWith(t, a.master, e); len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("left_with of an old event = %q, want one line with none", got)
	}
	a.wantLeft(t, a.ana, "an old event", []string{"Pensantus"})
}

func TestLeftCharactersGoWithTheReturnAndCountOnce(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.closeFight(t)
	a.wantLeft(t, a.master, "before anybody left")
	e = a.mustRemove(t, e, "Toren")
	if got := a.leftWith(t, a.ana, e); len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("left_with = %q, want one line with no creature", got)
	}
	if got := a.screenLeft(t); !slices.Equal(got, []string{"Toren saiu do combate"}) {
		t.Errorf("the table screen reads %q, want Toren alone", got)
	}
	a.wantLeft(t, a.master, "the master", []string{"Toren"})
	a.wantLeft(t, a.caio, "its player", []string{"Toren"})
	a.wantLeft(t, a.ana, "another player")
	e = a.mustJoinLate(t, e, a.toren)
	a.wantLeft(t, a.master, "back in the fight")
	a.wantLeft(t, a.caio, "back in the fight")
	e = a.mustRemove(t, e, "Toren")
	a.wantLeft(t, a.master, "gone again", []string{"Toren"})
	a.wantLeft(t, a.caio, "gone again", []string{"Toren"})

	// Once the fight ends the master still reads it, for who receives XP.
	a.endCombat(t, e)
	a.wantLeft(t, a.master, "after the end", []string{"Toren"})
	a.wantLeft(t, a.caio, "after the end, its player")
}

// Two characters gone: the master reads both in the order of their last leaves, each player only their own.
func TestLeftCharactersOfTwoWhoLeft(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.mustRemove(t, a.closeFight(t), "Toren")
	e = a.mustRemove(t, e, "Pensantus")
	a.wantLeft(t, a.master, "both gone", []string{"Toren"}, []string{"Pensantus"})
	e = a.mustRemove(t, a.mustJoinLate(t, e, a.toren), "Toren")
	a.wantLeft(t, a.master, "Toren gone last", []string{"Pensantus"}, []string{"Toren"})
	a.wantLeft(t, a.caio, "Toren's player", []string{"Toren"})
	a.wantLeft(t, a.ana, "Pensantus's player", []string{"Pensantus"})
}

// Neither a removed NPC (hidden or not) nor a creature the player dismissed is a leaver.
func TestLeftCharactersHoldOnlyPlayersCharacters(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	a.mustCastSummon(t, a.ana, a.pens, findFamiliar, nil, 0, []string{"monster:owl"}, "Nanquim")
	e := a.familiarFight(t, map[string]int32{"Toren": 18, "Pensantus": 10, "Sálvia": 1, "Nanquim": 2})
	owl := a.mustCreatures(t, a.ana, a.pens)[0]
	if _, err := a.ana.characters.DismissCreature(t.Context(), connect.NewRequest(&charactersv1.DismissCreatureRequest{CampaignId: a.campaignID, CreatureId: owl.GetId()})); err != nil {
		t.Fatalf("DismissCreature() error = %v", err)
	}
	a.mustRemove(t, e, "Goblin")
	a.wantLeft(t, a.master, "a dismissed creature and an NPC")
	a.wantLeft(t, a.ana, "a dismissed creature and an NPC, the owner")
	if got := a.screenLeft(t); !slices.Equal(got, []string{"Goblin saiu do combate"}) {
		t.Errorf("the table screen reads %q, want the Goblin the players saw", got)
	}
}

func TestLeftLineOfAHiddenNPCIsNotOnTheTableScreen(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 14, "Pensantus": 8, "Brisa": 2},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	a.mustRemove(t, e, "Goblin")
	if got := a.screenLeft(t); len(got) != 0 {
		t.Errorf("the table screen reads %q, want nothing of a hidden NPC", got)
	}
	a.wantLeft(t, a.master, "a hidden NPC")
}

func TestLeftCharactersEmptyForARemovalBeforeTheFightRuns(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 14, "Pensantus": 8, "Brisa": 2},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
		setup:    true,
	})
	e = a.mustRemove(t, e, "Pensantus")
	a.wantLeft(t, a.master, "in setup")
	if _, err := a.master.combat.BeginCombat(t.Context(), connect.NewRequest(&playv1.BeginCombatRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("BeginCombat() error = %v", err)
	}
	a.wantLeft(t, a.master, "the fight running")
	a.wantLeft(t, a.ana, "the fight running, its player")
}
