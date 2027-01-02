package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The wait the mover's player reads while an opportunity attack's damage is open names nobody (RN-10): the attacker here
// is hidden from every player.
func TestTheWaitOfAnOpenOpportunityDamageNamesNoHiddenAttacker(t *testing.T) {
	rt := newRollsTable(t)
	w, m := rt.world, rt.master
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.toTurn(labelToren)
	must(m.combat.OfferOpportunity(t.Context(), rq(&playv1.OfferOpportunityRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), MoverId: rt.ids[labelToren], ReactorId: rt.ids["EscondidoA"],
	})))
	offers := rt.encounterOf(m).GetOpportunityOffers()
	i := slices.IndexFunc(offers, func(o *playv1.OpportunityOffer) bool { return o.GetReactorId() == rt.ids["EscondidoA"] })
	if i < 0 || len(offers[i].GetAttacks()) == 0 {
		t.Fatalf("the offers = %v, want the hidden creature's with an attack", offers)
	}
	hit := rt.mustAttack(m, "EscondidoA", offers[i].GetAttacks()[0].GetKey(), labelToren, []int32{19, 19}, func(r *playv1.RollAttackRequest) {
		r.OpportunityOfferId = offers[i].GetId()
	})
	id := hit.GetPendingDamage().GetId()
	if id == "" {
		t.Fatalf("the hidden creature's attack = %v, want a hit", hit.GetRoll())
	}
	w.secrets.id("rolls-offer-damage", id)
	check := func(step string) {
		t.Helper()
		rt.ask(t, step)
		if got := rt.encounterOf(rt.caio).GetReactionWait().GetTitlePt(); got != "Esperando o mestre" {
			t.Errorf("%s: the mover's player reads the wait %q, want \"Esperando o mestre\"", step, got)
		}
		for name, p := range map[string]*person{"the master": m, "another player": rt.ana} {
			if got := rt.encounterOf(p).GetReactionWait(); got != nil {
				t.Errorf("%s: %s reads the wait %v", step, name, got)
			}
		}
	}
	check("a hidden attacker's damage to roll")
	rt.damage(m, id, func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_TypedSum{TypedSum: 3} })
	check("a hidden attacker's damage to apply")
}
