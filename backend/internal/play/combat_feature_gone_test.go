package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// An offer of a feature on a creature that left the fight by itself (#869). These tests need the database.

// The end of the summoner's concentration dismisses the creature and keeps its row: an offer on it is read by nobody,
// and its answer is refused.
func TestAFeatureOfferOnADismissedCreatureIsGone(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	race := riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	orla := a.featureNPC(t, race)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: orla.GetId()}},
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

	a.endConcentration(t, e, "Sálvia")
	if got := a.featureOffers(t, a.master); len(got) != 0 {
		t.Errorf("offers after the concentration ended = %v, want none", got)
	}
	_, err := a.useFeature(t, a.master, e, id, featurePush, nil)
	wantRiderOver(t, "UseHitRider(a dismissed target)", err)
}
