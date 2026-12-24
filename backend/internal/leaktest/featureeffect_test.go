package leaktest

import (
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The lasting effect a feature of the table offers on a hit (#869), on a skeleton that is immune to poison: the offer
// and its sentence are the attacker's player's and the master's, the reason the effect gave nothing the master's alone,
// and the table screen names no feature.

const featureVenomName = "Veneno Kwerty8765"

func venomEffects() []*rulesv1.TableEffect {
	return []*rulesv1.TableEffect{{
		Type: "hit_rider", Frequency: "each_hit", Lasts: "end_of_holder_turn",
		HitEffect: &rulesv1.TableSpellEffect{Conditions: []string{"condition:poisoned"}, Visibility: rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC},
	}}
}

func TestAFeaturesEffectIsTheAttackersAndTheMastersAlone(t *testing.T) {
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		key := rt.tableRaceOf(torenRaceName, featureVenomName, venomEffects())
		rt.changeToren(func(f *charactersv1.FullSheet) { f.RaceKey = key })
	})
	rt.buildRows()
	rt.toTurn(labelToren)
	rt.torenDamages(t, rt.caio, rt.torenHits(t))
	rt.ask(t, "the offer is open")

	mine, theMasters := rt.featureOffersOf(rt.caio), rt.featureOffersOf(rt.master)
	if len(mine) != 1 || len(theMasters) != 1 || len(rt.featureOffersOf(rt.ana)) != 0 {
		t.Fatalf("offers: Caio %v, master %v, Ana %v", mine, theMasters, rt.featureOffersOf(rt.ana))
	}
	if got := mine[0].GetEffectTextPt(); !strings.Contains(got, "seu próximo turno") {
		t.Errorf("Caio reads %q", got)
	}
	if got := theMasters[0].GetEffectTextPt(); strings.Contains(got, "seu") {
		t.Errorf("the master reads %q", got)
	}
	rt.secrets.id(kindFeaturePushOffer, mine[0].GetId(), rt.caio)
	rt.keepReply(t, rt.caio, "the answer", must(rt.caio.combat.UseHitRider(t.Context(), rq(&playv1.UseHitRiderRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), RiderId: mine[0].GetId(), Choice: playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY, IdempotencyKey: newKey(),
	}))))
	rt.ask(t, "the offer is answered")

	rt.checkWhoReadsTheReason(t)
}

// checkWhoReadsTheReason checks that the reason is on the master's line alone, and that the screen names no feature.
func (rt *rollsTable) checkWhoReadsTheReason(t *testing.T) {
	t.Helper()
	lines := rt.saveLines(rt.master)
	if len(lines) != 1 || lines[0].GetHitRider().GetNoEffectPt() == "" {
		t.Fatalf("the master reads %v, want the reason: the positive control", lines)
	}
	for _, p := range []*person{rt.caio, rt.ana} {
		theirs := rt.saveLines(p)
		if len(theirs) == 0 {
			t.Errorf("%s reads no line: the positive control", p.name)
		}
		for _, l := range theirs {
			if got := l.GetHitRider().GetNoEffectPt(); got != "" {
				t.Errorf("%s reads the reason %q", p.name, got)
			}
		}
	}
	screen := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign})))
	if len(screen.GetStage().GetCombat().GetLog()) == 0 {
		t.Error("the table screen prints no line of the turn: the positive control")
	}
	for _, line := range screen.GetStage().GetCombat().GetLog() {
		if strings.Contains(line, "Kwerty8765") {
			t.Errorf("the table screen names the table's feature: %q", line)
		}
	}
}
