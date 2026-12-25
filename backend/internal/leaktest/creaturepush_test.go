package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The push a table creature's own attack offers on a hit (#874). Ana's cannon hits an enemy, she rolls the damage and
// answers the offer. The offer is the owner's and the master's: another player and the table screen read no offer id,
// and an answer of theirs is refused as one for an offer that does not exist. The enemy's save, its die and its total,
// are the master's.

const (
	creaturePushFoeFace = 2 // the enemy's save: it fails

	kindCreaturePushOffer = "creature-push-offer"
)

func pushingShot() *rulesv1.TableCreatureAttack {
	return &rulesv1.TableCreatureAttack{
		NamePt: "Disparo", RangeFt: 120, DiceCount: 1, DiceSides: 10, DamageType: "damage-type:force", ToHit: "prof()",
		HitRider: &rulesv1.TableEffect{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 10, SaveAbility: "str", Ability: "str"},
	}
}

// pushOffersOf are the offers of a creature's push p reads.
func (w *world) pushOffersOf(p *person) []*playv1.HitRiderOffer {
	w.t.Helper()
	var out []*playv1.HitRiderOffer
	for _, o := range must(p.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter().GetHitRiders() {
		if o.GetKind() == playv1.HitRiderKind_HIT_RIDER_KIND_FEATURE {
			out = append(out, o)
		}
	}
	return out
}

// foeID is the combatant id of the enemy.
func (w *world) foeID() string {
	w.t.Helper()
	for _, c := range must(w.master.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter().GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_NPC {
			return c.GetId()
		}
	}
	w.t.Fatal("no enemy")
	return ""
}

// shootAndOffer has Ana shoot the foe with the cannon and roll the damage, and keeps the offer's id as a secret of hers.
func (w *world) shootAndOffer(t *testing.T, creatureID string) string {
	t.Helper()
	ctx := t.Context()
	cannon := w.creatureIn(w.master, "master").GetId()
	if cannon != creatureID {
		t.Fatalf("creature = %s, want %s", cannon, creatureID)
	}
	var key string
	for _, a := range must(w.master.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: cannon,
	}))).GetOptions().GetAttacks() {
		if a.GetAttack().GetNamePt() == "Disparo" {
			key = a.GetAttack().GetKey()
		}
	}
	foe := w.foeID()
	must(w.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: foe, IdempotencyKey: newKey(),
	})))
	for _, c := range w.secrets.list {
		if c.kind == "commanded-foe-name" { // the master showed the enemy to everybody
			c.public = true
		}
	}
	w.dice.ScriptFor(t, 20, 19)
	shot := must(w.ana.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), AttackerId: cannon, AttackKey: key,
		TargetId: foe, IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true},
	})))
	w.dice.ScriptFor(t, 10, 1)
	must(w.ana.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), PendingDamageId: shot.GetPendingDamage().GetId(),
		IdempotencyKey: newKey(), Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
	})))
	offers := w.pushOffersOf(w.ana)
	if len(offers) != 1 || offers[0].GetActionNamePt() != "Empurrão" {
		t.Fatalf("Ana reads the offers %v, want the push", offers)
	}
	id := offers[0].GetId()
	w.secrets.id(kindCreaturePushOffer, id, w.ana)
	return id
}

// pushReadsOfTheOthers inspects what Caio and the table screen read.
func (w *world) pushReadsOfTheOthers(t *testing.T, step string) {
	t.Helper()
	for _, r := range w.reads(w.caio) {
		for _, f := range w.inspect(w.caio, r, nil) {
			t.Errorf("%s: %s: %s", step, w.caio.name, f)
		}
	}
	screen := w.master.call(playv1connect.TableScreenServiceGetTableScreenProcedure, &playv1.GetTableScreenRequest{CampaignId: w.campaign})
	if !screen.ok() {
		t.Fatalf("%s: the table screen: %d %s", step, screen.status, screen.body)
	}
	for _, f := range w.inspect(w.tvReader(), screen, nil) {
		t.Errorf("%s: the table screen: %s", step, f)
	}
}

// riderLineOf is the only line of a rider's answer p reads.
func (w *world) riderLineOf(t *testing.T, p *person) *playv1.CombatLogHitRider {
	t.Helper()
	var out []*playv1.CombatLogHitRider
	for _, r := range must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()}))).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_RIDER {
				out = append(out, en.GetHitRider())
			}
		}
	}
	if len(out) != 1 {
		t.Fatalf("%s reads the rider lines %v, want one", p.name, out)
	}
	return out[0]
}

func TestACreaturesPushIsTheOwnersAndTheMastersAlone(t *testing.T) {
	w, creatureID := commandedWorldWith(t, pushingShot())
	ctx := t.Context()
	id := w.shootAndOffer(t, creatureID)
	if got := w.pushOffersOf(w.master); len(got) != 1 || got[0].GetId() != id {
		t.Errorf("the master reads %v, want the offer: the positive control", got)
	}
	if got := w.pushOffersOf(w.caio); len(got) != 0 {
		t.Errorf("Caio reads the offers %v", got)
	}
	w.pushReadsOfTheOthers(t, "the offer is open")
	answer := func(p *person, id string) (*playv1.UseHitRiderResponse, error) {
		res, err := p.combat.UseHitRider(ctx, rq(&playv1.UseHitRiderRequest{
			CampaignId: w.campaign, EncounterId: w.encounter.GetId(), RiderId: id, Choice: playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH, IdempotencyKey: newKey(),
		}))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}
	_, theirs := answer(w.caio, id)
	_, bogus := answer(w.caio, newKey())
	if theirs == nil || bogus == nil || theirs.Error() != bogus.Error() {
		t.Errorf("Caio's refusals differ: %v and %v", theirs, bogus)
	}
	w.dice.ScriptFor(t, 20, creaturePushFoeFace)
	if _, err := answer(w.ana, id); err != nil {
		t.Fatalf("Ana's answer: %v", err)
	}
	w.checkPushLines(t)
	w.pushReadsOfTheOthers(t, "the offer is answered")
}

// checkPushLines checks the line of the answer: the enemy's numbers are the master's to read.
func (w *world) checkPushLines(t *testing.T) {
	t.Helper()
	if line := w.riderLineOf(t, w.master); line.GetD20() != creaturePushFoeFace || line.GetDc() == 0 {
		t.Errorf("the master's line = %v, want the enemy's die and the DC: the positive control", line)
	}
	for _, p := range []*person{w.ana, w.caio} {
		if line := w.riderLineOf(t, p); line.GetNumbers() || line.GetD20() != 0 || line.GetSaveTotal() != 0 || line.GetDc() != 0 {
			t.Errorf("%s reads the enemy's numbers: %v", p.name, line)
		}
	}
}
