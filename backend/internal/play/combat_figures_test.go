package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The damage figures of a stat block's attacks (#1034) are the master's alone (RN-20). These tests need the database
// (MEURPG_TEST_DATABASE_URL).

const (
	swarmBites         = "monster:swarm-of-rats#bites"
	hobgoblinLongsword = "monster:hobgoblin#longsword"
)

// figureLine is the attack line with the key, or with the name of the action on an NPC's sheet.
func figureLine(res *playv1.GetTurnOptionsResponse, key, name string) *rulesv1.Attack {
	for _, o := range res.GetOptions().GetAttacks() {
		if at := o.GetAttack(); at.GetKey() == key || at.GetNamePt() == name {
			return at
		}
	}
	return nil
}

// An NPC's grip is the master's choice; a player reads nothing of the NPC's turn.
func TestFigures_AreTheMastersAlone(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:hobgoblin", false)
	at := figureLine(a.mustOptions(t, a.master, e, who), hobgoblinLongsword, "Espada longa")
	if len(at.GetFigures()) != 2 || at.GetFigures()[1].GetKind() != rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS || at.GetFigureInForce().GetDamage() != "1d8+1" {
		t.Errorf("the master's Longsword = %v, want both figures, the first in force", at)
	}
	for _, u := range []*user{a.caio, a.ana} {
		_, err := a.options(t, u, e, who)
		wantCode(t, "a player reading the NPC's turn", err, connect.CodePermissionDenied)
	}
	for _, tc := range []struct {
		u    *user
		want int
	}{{a.master, 2}, {a.caio, 0}} {
		res, err := tc.u.content.GetCreature(t.Context(), connect.NewRequest(&rulesv1.GetCreatureRequest{CampaignId: a.campaignID, Key: "monster:hobgoblin"}))
		if err != nil {
			t.Fatalf("GetCreature() error = %v", err)
		}
		got := 0
		for _, act := range res.Msg.GetCreature().GetActions() {
			got += len(act.GetFigures())
		}
		if got != tc.want {
			t.Errorf("GetCreature() figures = %d, want %d", got, tc.want)
		}
	}
}

// The player who owns a creature reads its turn with no figure; the master reads them.
func TestFigures_APlayersCreatureHasNoneForItsPlayer(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.give(t, c.toren, "monster:hobgoblin", "Grum")
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.goblins.GetId(), Count: 1}},
		npcRolls: []int{2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1, "Grum": 15},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {6, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}, "Grum": {7, 7}, "Goblin": {8, 7}},
	})
	e = c.mustEndTurn(t, c.caio, e)
	mine := figureLine(c.mustOptions(t, c.caio, e, "Grum"), hobgoblinLongsword, "")
	if mine == nil || len(mine.GetFigures()) != 0 || mine.GetFigureInForce() != nil || mine.GetAppFigure() != nil {
		t.Errorf("its player's Longsword = %v, want no figure", mine)
	}
	if at := figureLine(c.mustOptions(t, c.master, e, "Grum"), hobgoblinLongsword, ""); len(at.GetFigures()) != 2 {
		t.Errorf("the master's Longsword = %v, want both figures", at)
	}
}

// A swarm at half of its hit points or fewer rolls the other figure: the app's pick.
func TestFigures_ASwarmsHalfIsTheAppsPick(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:swarm-of-rats", false)
	whole := figureLine(a.mustOptions(t, a.master, e, who), swarmBites, "Mordidas")
	if whole.GetAppFigure().GetDamage() != "2d6" || len(whole.GetFigures()) != 0 {
		t.Errorf("a whole swarm's bites = %v", whole)
	}
	e, err := a.adjustHP(t, e, who, damageHP(12)) // 24 hit points: 12 left is half
	if err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	half := figureLine(a.mustOptions(t, a.master, e, who), swarmBites, "Mordidas")
	if half.GetAppFigure().GetKind() != rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_HALF_HIT_POINTS || half.GetFigureInForce().GetDamage() != "1d6" {
		t.Errorf("a half swarm's bites = %v", half)
	}
}
