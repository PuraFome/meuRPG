package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// An NPC that enters on the party's side is of the party from the first roll: no SetCombatantSide in these tests.

func TestRN21_AnAllyFromTheStartTakesNoOpportunityAttack(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.capitao.GetId(), Side: allySide}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {6, 7}, "Pensantus": {3, 9}, "Brisa": {2, 9}, "Capitão Goblin": {7, 8}, "Goblin": {7, 7}},
	})
	res, err := c.moveResponse(t, c.caio, "Toren", 4, 7) // out of the reach of both
	if err != nil || !res.GetProvoked() {
		t.Fatalf("MoveCombatant(Toren) = (%v, %v), want provoked", res, err)
	}
	if got := c.offersOf(t, c.master); len(got) != 1 || got[0].GetReactorLabel() != "Goblin" {
		t.Errorf("the offers are %v, want the Goblin's alone", got)
	}
}

// A creature gives cover by standing on the line, whatever its side: an ally of the party does as a character does.
func TestRN21_AnAllyFromTheStartGivesCoverAsThePartyDoes(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.capitao.GetId(), Side: allySide}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Pensantus": 18, "Toren": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Pensantus": {12, 7}, "Toren": {6, 7}, "Brisa": {4, 7}, "Capitão Goblin": {12, 13}, "Goblin": {16, 7}},
	})
	c.passTo(t, e, "Pensantus")
	if tg := c.coverOfFireBolt(t, "Goblin"); tg.GetCover() != playv1.CoverDegree_COVER_DEGREE_NONE {
		t.Fatalf("Goblin = %v, want no cover with the line free", tg)
	}
	c.mustMove(t, c.master, "Capitão Goblin", 14, 7)
	if tg := c.coverOfFireBolt(t, "Goblin"); tg.GetCover() != playv1.CoverDegree_COVER_DEGREE_HALF {
		t.Errorf("Goblin = %v, want half cover behind the ally", tg)
	}
}

// The preview of an area reads the side: an NPC of the party is an ally of a player's caster, as the player's characters
// and creatures are.
func TestRN21_AnAreaReadsAnAllyBySide(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 9,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt},
			[]string{findFamiliar, fireball}, []string{findFamiliar, fireball})
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, nil, nil, nil,
			[]string{conjureAnimals})
	})
	a.mustCastSummon(t, a.ana, a.pens, findFamiliar, nil, 0, []string{"monster:owl"}, "Nanquim")
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId(), Side: allySide}},
		npcRolls: []int{1, 1},
		players:  map[string]int32{"Pensantus": 18, "Toren": 10, "Sálvia": 2, "Nanquim": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Capitão Goblin": {4, 4}, "Nanquim": {3, 4}, "Pensantus": {12, 3}, "Sálvia": {12, 8}},
	})
	res, err := a.previewArea(t, e, "Pensantus", fireball, &playv1.SpellSlot{Level: 3}, 4, 3)
	if err != nil {
		t.Fatalf("PreviewSpellArea() error = %v", err)
	}
	for label, ally := range map[string]bool{"Goblin": false, "Capitão Goblin": true, "Nanquim": true, "Toren": true} {
		if tg := previewTarget2(t, res, label); tg.GetAlly() != ally {
			t.Errorf("%s: ally = %v, want %v", label, tg.GetAlly(), ally)
		}
	}
}

// previewArea is Ana's preview of an area spell with its point of origin on the square.
func (a *armed) previewArea(t *testing.T, e *playv1.Encounter, caster, spell string, slot *playv1.SpellSlot, col, row int32) (*playv1.PreviewSpellAreaResponse, error) {
	t.Helper()
	res, err := a.ana.combat.PreviewSpellArea(t.Context(), connect.NewRequest(&playv1.PreviewSpellAreaRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CasterId: byLabel(t, e, caster).GetId(), SpellKey: spell, Slot: slot,
		Area: &playv1.PreviewSpellAreaRequest_Origin{Origin: &playv1.SpellOrigin{Col: col, Row: row}},
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}
