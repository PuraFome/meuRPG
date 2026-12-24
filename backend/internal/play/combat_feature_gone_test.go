package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// An offer of a feature on a creature that left the fight by itself (#869). These tests need the database.

// An offer on a summoned creature that was dismissed is read by nobody, and its answer is refused.
func TestAFeatureOfferOnADismissedCreatureIsGone(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	race := riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Orla",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8},
			RaceKey:    race, Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}}, WeaponKeys: []string{greataxe},
			FeatureChoiceKeys: styleOf("class:fighter", 5, nil),
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Orla) error = %v", err)
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}},
		npcRolls: []int{2},
		players:  map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12},
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Orla": {4, 3}, "Pensantus": {10, 3}, "Sálvia": {6, 5}},
	})
	e = a.toSalvia(t, e)
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	a.stand(t, map[string][2]int32{"Orla": {7, 3}}) // beside the Large wolf, on (7..8, 4..5)
	a.h.roller.queue(15)
	hit := a.mustAttackAsReaction(t, e, "Orla", greataxe, "Lobo atroz 1")
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(2))
	id := a.oneFeatureOffer(t, a.master).GetId()

	wolf := byLabel(t, a.get(t, a.master), "Lobo atroz 1").GetCreatureId()
	if _, err := a.bia.characters.DismissCreature(t.Context(), connect.NewRequest(&charactersv1.DismissCreatureRequest{CampaignId: a.campaignID, CreatureId: wolf})); err != nil {
		t.Fatalf("DismissCreature() error = %v", err)
	}
	if got := a.featureOffers(t, a.master); len(got) != 0 {
		t.Errorf("offers after the dismissal = %v, want none", got)
	}
	_, err = a.useFeature(t, a.master, e, id, featurePush, nil)
	wantRiderOver(t, "UseHitRider(a dismissed target)", err)
}
