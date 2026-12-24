package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Desfazer of an attack on a warded bearer that waited for the bearer's Shield: the answer is taken back, so the attack
// waits for the question again.

func TestUndoOfAnAttackHeldByAQuestionOnAWardedBearer(t *testing.T) {
	t.Parallel()
	heroes := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 7,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt}, []string{shieldSpell}, []string{shieldSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, []string{maceKey}, []string{sacredFlame}, nil, []string{protectionKey})
	})
	a, e, foe := wardFight(t, heroes, "monster:skeleton", "Pensantus")
	key, tg := a.strikeOn(t, e, foe, "Pensantus")
	if !carriesKind(tg.GetSources(), protectionKind) {
		t.Fatalf("the sources = %v, want the ward", tg.GetSources())
	}
	a.h.roller.queue(10, 10)
	hit := a.mustAttack(t, a.master, e, foe, key, "Pensantus", inAppRoll).GetPendingDamage()
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_SHIELD)
	if w == nil {
		t.Fatalf("Pensantus's windows = %v, want Shield", a.windows(t, a.ana))
	}
	a.mustAnswer(t, a.ana, e, w.GetId(), useAnswer(1))
	a.h.roller.drain()
	if got := usedSlots(a.vitals(t, a.pens), 1); got != 1 {
		t.Fatalf("1st level slots used = %d after Shield, want 1", got)
	}

	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := usedSlots(a.vitals(t, a.pens), 1); got != 0 {
		t.Errorf("1st level slots used = %d after the undo, want 0", got)
	}
	if a.reactionUsedBy(t, "Pensantus") {
		t.Error("the undo did not give the reaction back")
	}
	if got := a.pendingStatus(t, hit.GetId()); got != pendingAwaitingReaction {
		t.Errorf("the hit is %q after the undo, want it waiting again", got)
	}
	if a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_SHIELD) == nil {
		t.Error("the Shield question is not open again")
	}
	a.mustWard(t, "Pensantus")
}
