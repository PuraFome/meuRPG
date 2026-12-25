package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The attacks outside a creature's turn (RN-25): a legendary one from beside puts
// the pair on, a missile thrown back puts nothing on.

// unarmedStrike is the vampire's first attack, a reach of 5 feet.
const unarmedStrike = "basic:0"

// A legendary attack with a reach of 5 feet puts the pair on, as any melee attack.
func TestBeside_ALegendaryAttackPutsThePairOn(t *testing.T) {
	t.Parallel()
	a, e, vampire := creatureFight(t, true, vampireKey, false)
	a.passTo(t, e, "Toren")
	res, err := a.legendaryAttack(t, e, vampire, "unarmed-strike", unarmedStrike, "Toren", 2)
	if err != nil {
		t.Fatalf("RollAttack(legendary) error = %v", err)
	}
	if !res.GetNowBeside() {
		t.Error("now_beside = false on a legendary attack, want true")
	}
	a.wantBeside(t, "after the legendary attack", map[string][]string{vampire: {"Toren"}, "Toren": {vampire}})
}

// The arrow a monk catches and throws back is no attack from beside.
func TestBeside_AThrowBackPutsNothingOn(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = monkThree(t, a)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3, abilities(10, 16, 14, 16, 8), []string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Reator": 10, "Brisa": 1}, reveal: []string{"Goblin"}, theatre: true,
	})
	e = a.passTo(t, e, "Goblin")
	hit := a.mustAttack(t, a.master, e, "Goblin", shortBow, "Reator", d20(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES)
	a.mustAnswer(t, a.ana, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		r.Answer, r.Roll = playv1.ReactionChoice_REACTION_CHOICE_USE, &playv1.AnswerReactionRequest_Typed{Typed: 8}
	})
	thrown, err := a.throwBack(t, a.ana, e, w.GetId(), "Reator", "Goblin", d20(15))
	if err != nil {
		t.Fatalf("RollAttack(throw back) error = %v", err)
	}
	if thrown.GetNowBeside() {
		t.Error("now_beside = true on a throw back")
	}
	a.wantBeside(t, "after the throw back", map[string][]string{"Reator": {}, "Goblin": {}})
}
