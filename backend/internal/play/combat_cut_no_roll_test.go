package play

import (
	"maps"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A cast that is countered opens no Cutting Words window, so it has no cut line. A cast of several rays at one target is cut
// but no single roll is the one cut: its lines end with the die and no number or outcome.

// counteredCast is Pensantus casting Acid Arrow at Bardo, with Trova beside him and a wizard of the master's who has
// Counterspell.
func counteredCast(t *testing.T) *twoBards {
	t.Helper()
	var bardo, trova, mago *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, scores16(), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt},
			[]string{acidArrow}, []string{acidArrow})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores16(), []string{rapier}, nil)
		bardo, trova, mago = enemyBard(t, a, "Bardo"), enemyBard(t, a, "Trova"), counterMage(t, a, "Mago")
	})
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: trova.GetId()}, {CharacterId: mago.GetId()}},
		npcRolls: []int{3, 2, 1},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Bardo", "Trova", "Mago"},
		at: map[string][2]int32{"Toren": {3, 3}, "Bardo": {4, 3}, "Trova": {4, 4}, "Mago": {5, 5}, "Pensantus": {10, 3}, "Brisa": {4, 9}},
	})
	return &twoBards{a: a, e: a.passTo(t, e, "Pensantus"), roller: "Pensantus", others: a.spellReaders()}
}

// counterMage is a wizard of the master's who prepared Counterspell.
func counterMage(t *testing.T, a *armed, name string) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 10), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:wizard", 5, "")},
		PreparedSpellKeys: []string{"spell:counterspell"},
	}}}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

func (tb *twoBards) counter(t *testing.T) {
	t.Helper()
	w := tb.a.windowOf(t, tb.a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if w == nil {
		t.Fatal("no Counterspell window")
	}
	tb.a.mustAnswer(t, tb.a.master, tb.e, w.GetId(), useAnswer(3))
}

func TestACounteredCastHasNoCutLine(t *testing.T) {
	t.Parallel()
	tb := counteredCast(t)
	if _, err := tb.a.castKey(t, tb.a.ana, tb.e, "Pensantus", acidArrow, slotOfLevel(2), tb.a.at(t, "Bardo"), d20Face(15), newKey()); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	tb.counter(t)
	if w := tb.a.windowOf(t, tb.a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS); w != nil {
		t.Errorf("a Cutting Words window is open after the counter: %v", w)
	}
	users := map[string]*user{"the master": tb.a.master}
	maps.Copy(users, tb.others)
	for who, u := range users {
		for _, l := range tb.a.cutLinesOf(t, u, tb.e) {
			if strings.Contains(l, cutWords) {
				t.Errorf("%s reads %q, want no Cutting Words line", who, l)
			}
		}
	}
}

func TestTheCutLinesOfSeveralRaysHaveNoNumbers(t *testing.T) {
	t.Parallel()
	for count, two := range bothCounts() {
		t.Run(count, func(t *testing.T) {
			t.Parallel()
			severalRaysCase(t, two)
		})
	}
}

// severalRaysCase sends the three rays of Scorching Ray at Bardo and has one or two bards cut the cast.
func severalRaysCase(t *testing.T, two bool) {
	t.Helper()
	tb := enemyBardsAgainstASpell(t, scorchingRay)
	rays := rayTargets(t, tb.a, map[string]int32{"Bardo": 3}, "Bardo")
	if _, err := tb.a.cast(t, tb.a.ana, tb.e, "Pensantus", scorchingRay, slotOfLevel(2), rays, poolInApp); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	labels := []string{tb.cut(t, tb.a.master, cutWith(5))}
	if two {
		labels = append(labels, tb.cut(t, tb.a.master, cutWith(3)))
	} else {
		tb.cut(t, tb.a.master, passAnswer)
	}
	dice := []string{"d6 (5)", "d6 (3)"}
	for i, bard := range labels {
		tb.wantLine(t, "the master", tb.a.master, bard, bard+cutWords+dice[i]+" subtraído do ataque de Pensantus.")
		for who, u := range tb.others {
			tb.wantLine(t, who, u, bard, bard+cutWords+"o ataque de Pensantus diminuiu.")
		}
	}
}
