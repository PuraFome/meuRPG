package leaktest

import (
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A druid's temporary hit points take a blow before the beast does. The damage line tells nobody how much they took, as for a
// druid in her own shape above 0, and neither another player nor the table screen reads the field, whether or not the attacker
// is still hidden from them.
func TestTheDamageLineOfABeastTellsNothingOfTemporaryHitPoints(t *testing.T) {
	for name, hidden := range map[string]bool{"a creature in sight": false, "a hidden creature": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.withoutFog()
			toren := w.beastBlow(t, hidden)
			w.wantNothingOfTemporaryHitPoints(t, toren, hidden)
		})
	}
}

// beastBlow has the bandit hit Toren in a wolf's form, with temporary hit points that take the whole blow, and, with hidden,
// hides the bandit again before the master applies it. It returns Toren's combatant.
func (w *world) beastBlow(t *testing.T, hidden bool) *playv1.Combatant {
	t.Helper()
	const temp, blow = 817, 21
	toren, bandit := w.banditsTurn()
	// Toren is made a druid after the turn is set up, and takes the form on his own turn.
	ch := must(w.master.characters.GetCharacter(t.Context(), rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	must(w.master.characters.UpdateCharacter(t.Context(), rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: ch.GetId(), Revision: ch.GetRevision(), Name: ch.GetName(), Sheet: w.fullSheet("class:druid", "race:human", 8),
	})))
	// Pensantus is at 0 in this world: up again, or the turns stop at her death save.
	must(w.master.play.AdjustCharacterVitals(t.Context(), rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: w.pens.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.pens.GetId()), HitPointsCurrent: proto.Int32(5),
	})))
	w.passTurnsTo(toren.GetId())
	must(w.caio.play.AssumeWildShape(t.Context(), rq(&playv1.AssumeWildShapeRequest{CampaignId: w.campaign, CharacterId: ch.GetId(), IdempotencyKey: newKey(), BeastKey: "monster:wolf"})))
	w.passTurnsTo(bandit.GetId())
	must(w.master.play.AdjustCharacterVitals(t.Context(), rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: ch.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, ch.GetId()),
		HitPointsTemporary: proto.Int32(temp),
	})))
	hit := w.banditsBlow(toren, bandit)
	if hidden {
		must(w.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: bandit.GetId(), IdempotencyKey: newKey(), Hidden: true})))
	}
	w.applyBlow(hit, blow)
	return toren
}

func (w *world) wantNothingOfTemporaryHitPoints(t *testing.T, toren *playv1.Combatant, hidden bool) {
	t.Helper()
	for _, p := range []*person{w.master, w.caio, w.ana} {
		line := w.appliedTo(p, toren)
		if want := !hidden || p == w.master; (line != nil) != want { // a hidden creature's blow is the master's line alone
			t.Errorf("%s reads the line of the blow = %v, want %v", p.name, line != nil, want)
		}
		if line.GetTempHpAbsorbed() != 0 {
			t.Errorf("%s reads that the temporary hit points took %d, want nothing", p.name, line.GetTempHpAbsorbed())
		}
	}
	const left = `hitPointsTemporary":796` // of 817, after a blow of 21
	if !anyHolds(w.reads(w.master), left) {
		t.Error("the master does not read 796 temporary hit points: the blow did not take them, and the search below proves nothing")
	}
	if anyHolds(w.reads(w.ana), "tempHpAbsorbed") || anyHolds(w.reads(w.ana), left) {
		t.Error("Ana reads the temporary hit points")
	}
	if screen := protojsonText(w.readScreen(t, "after the blow", w.tvReader(), nil)); contains([]byte(screen), "tempHpAbsorbed") || contains([]byte(screen), "hitPointsTemporary") {
		t.Error("the table screen carries the temporary hit points")
	}
}
