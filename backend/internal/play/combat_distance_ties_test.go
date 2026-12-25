package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// What rides on the distance beside the roll itself: an approved request for a
// better mode, the targets the character does not see and a feat that ignores
// cover.

// requestFar asks the master for a better mode for Toren's shot from the distance.
func (a *armed) requestFar(t *testing.T, e *playv1.Encounter, d playv1.AttackDistance) string {
	t.Helper()
	res, err := a.caio.combat.RequestRollMode(t.Context(), connect.NewRequest(&playv1.RequestRollModeRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), AttackerId: a.id(t, "Toren"), AttackKey: longbowKey, TargetId: a.id(t, "Goblin"),
		RollMode: rolledAdvantage, Reason: "o vento ajuda", IdempotencyKey: newKey(), Distance: d,
	}))
	if err != nil {
		t.Fatalf("RequestRollMode() error = %v", err)
	}
	return res.Msg.GetRequest().GetId()
}

// An approved request counts only for the distance it was asked from.
func TestDistance_AnApprovedRequestIsForItsDistance(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		asked, rolled playv1.AttackDistance
		used          bool
	}{
		"asked in reach, rolled at long":    {asked: farInReach, rolled: farLong},
		"asked in reach, rolled in reach":   {asked: farInReach, rolled: farInReach, used: true},
		"asked with nothing said, in reach": {rolled: farInReach, used: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			id := a.requestFar(t, e, tc.asked)
			if err := a.answerMode(t, a.master, e, id, rolledAdvantage); err != nil {
				t.Fatalf("AnswerRollModeRequest() error = %v", err)
			}
			a.h.roller.queue(8, 9)
			res, err := a.attack(t, a.caio, e, "Toren", longbowKey, "Goblin", far(tc.rolled, func(r *playv1.RollAttackRequest) {
				inAppRoll(r)
				r.RollModeRequestId = id
			}))
			if !tc.used {
				wantCode(t, "RollAttack with a request from another distance", err, connect.CodeInvalidArgument)
				return
			}
			if err != nil {
				t.Fatalf("RollAttack() error = %v", err)
			}
			if got := res.GetRoll().GetMode(); got != rolledAdvantage {
				t.Errorf("the roll's mode = %v, want the master's advantage", got)
			}
		})
	}
}

// A target the character does not see is marked for the master, with its entries.
func TestDistance_ATargetNotSeenKeepsItsEntries(t *testing.T) {
	t.Parallel()
	a, e := hiddenBeside(t)
	tg := targetOf(a.mustOptions(t, a.master, e, "Toren"), longbowKey, "Capitão Goblin")
	if !tg.GetNotSeen() || !tg.GetUntargetable() {
		t.Errorf("the hidden target = not_seen %v, untargetable %v; want both", tg.GetNotSeen(), tg.GetUntargetable())
	}
	if len(tg.GetAtDistance()) == 0 {
		t.Error("the master's entry of the hidden target has no at_distance")
	}
}

// newDistanceSharpshooter is the party of theatreThree with a feat that lets
// Toren's ranged weapon attacks ignore half cover, and a handaxe.
func newDistanceSharpshooter(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableFeat{TableFeat: &rulesv1.TableFeat{
				NamePt: "Atirador de elite", DescPt: []string{"Um talento da mesa."},
				Effects: []*rulesv1.TableEffect{{Type: "ranged_attack", Applies: "weapon", IgnoreCover: true}},
			}},
		}))
		if err != nil {
			t.Fatalf("CreateTableEntry() error = %v", err)
		}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 14, 14, 10, 8), []string{handaxeKey}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 2, abilities(16, 14, 14, 10, 8), []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(16, 14, 14, 10, 8), []string{battleaxe}, nil)
		cur := a.master.character(t, a.toren)
		sheet := cur.GetSheet()
		sheet.GetFull().FeatKeys = append(sheet.GetFull().GetFeatKeys(), res.Msg.GetEntry().GetKey())
		if _, err := a.master.characters.UpdateCharacter(t.Context(), connect.NewRequest(&charactersv1.UpdateCharacterRequest{
			CampaignId: a.campaignID, CharacterId: cur.GetId(), Revision: cur.GetRevision(), Name: cur.GetName(), Sheet: sheet,
		})); err != nil {
			t.Fatalf("UpdateCharacter() error = %v", err)
		}
	})
	e := a.theatreThree(t)
	return a, e
}

// The feat ignores the cover of a weapon thrown, not of the same weapon from beside.
func TestDistance_CoverIgnoredByAFeatFollowsTheDistance(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		distance playv1.AttackDistance
		cover    playv1.CoverDegree
	}{
		"nothing said": {cover: playv1.CoverDegree_COVER_DEGREE_HALF},
		"beside":       {distance: farBeside, cover: playv1.CoverDegree_COVER_DEGREE_HALF},
		"in reach":     {distance: farInReach, cover: playv1.CoverDegree_COVER_DEGREE_NONE},
		"long":         {distance: farLong, cover: playv1.CoverDegree_COVER_DEGREE_NONE},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := newDistanceSharpshooter(t)
			if _, err := a.master.combat.SetCombatantCover(t.Context(), connect.NewRequest(&playv1.SetCombatantCoverRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
				Cover: playv1.CoverDegree_COVER_DEGREE_HALF,
			})); err != nil {
				t.Fatalf("SetCombatantCover() error = %v", err)
			}
			a.h.roller.queue(8, 9)
			res := a.mustAttack(t, a.caio, e, "Toren", handaxeKey, "Goblin", far(tc.distance, inAppRoll))
			if got := res.GetRoll().GetCover(); got != tc.cover {
				t.Errorf("the roll's cover = %v, want %v", got, tc.cover)
			}
		})
	}
}
