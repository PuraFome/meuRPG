package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A roll that waits for a Bardic Inspiration answer in a combat without a map (RN-10, RN-25), with a hidden creature
// beside the roller: the question, the held rolls and the answer say nothing of the creature, compared with the same
// fight without it there.
func TestAHeldRollWithAHiddenCreatureBesideTellsNothingOfIt(t *testing.T) {
	for name, spell := range map[string]bool{"a shot": false, "a spell": true} {
		for where, hiddenBeside := range map[string]bool{"with the hidden creature beside": true, "without": false} {
			t.Run(name+" "+where, func(t *testing.T) { heldRollOfACaster(t, spell, hiddenBeside) })
		}
	}
}

func heldRollOfACaster(t *testing.T, spell, hiddenBeside bool) {
	t.Helper()
	f := newBesideCaster(t, hiddenBeside)
	ctx := t.Context()
	// A d8 on the roller, as the bard's inspiration would.
	if _, err := f.pool.Exec(ctx, `UPDATE combatants SET inspiration_sides = 8, inspiration_expires_round = 50 WHERE id = $1`, f.caster); err != nil {
		t.Fatal(err)
	}
	var offer *playv1.HeldRollOffer
	var held string
	if spell {
		res := must(f.ana.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
			CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CasterId: f.caster, SpellKey: "spell:guiding-bolt", Slot: &playv1.SpellSlot{Level: 1},
			Targets:        []*playv1.SpellTarget{{CombatantId: f.seen, Distance: playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH}},
			IdempotencyKey: newKey(), Roll: &playv1.CastSpellRequest_RollInApp{RollInApp: true},
		})))
		offer, held = res.GetHeldRollOffer(), jsonOf(res)
	} else {
		res := must(f.ana.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
			CampaignId: f.campaign, EncounterId: f.encounter.GetId(), AttackerId: f.caster, AttackKey: f.crossbow, TargetId: f.seen, IdempotencyKey: newKey(),
			Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true}, Distance: playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH,
		})))
		offer, held = res.GetHeldRollOffer(), jsonOf(res)
	}
	if offer.GetDie() == nil {
		t.Fatalf("the roll did not wait for the die: %s", held)
	}
	requireClean(t, f.ana.name, "the held roll", held, f.needles)
	for _, p := range []*person{f.ana, f.caio, f.master} {
		list := jsonOf(must(p.resources.ListHeldRolls(ctx, rq(&playv1.ListHeldRollsRequest{CampaignId: f.campaign}))))
		if p != f.master {
			requireClean(t, p.name, "the held rolls", list, f.needles)
		}
		if p != f.caio {
			requireHolds(t, p.name, "the held rolls", list, []string{offer.GetHoldId()})
		}
	}
	answer := jsonOf(must(f.ana.resources.AnswerHeldRoll(ctx, rq(&playv1.AnswerHeldRollRequest{
		CampaignId: f.campaign, HoldId: offer.GetHoldId(), IdempotencyKey: newKey(), Answer: dieAnswerOf(3),
	}))))
	requireClean(t, f.ana.name, "her answer", answer, f.needles)
	unnamedSource(t, f.ana.name, "her answer", answer, hiddenBeside)
	f.othersReadNothing(t)
}
