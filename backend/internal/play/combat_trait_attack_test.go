package play

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The attack a trait of the stat block gives as a bonus action (Rampage, Pounce, #1749). The master answers for what
// made the creature entitled to it. These tests need the database (MEURPG_TEST_DATABASE_URL).

const ruleTrait = rulesv1.BonusAttackRule_BONUS_ATTACK_RULE_TRAIT

// wantTraitEconomy fails unless the combatant's action and bonus action read as said.
func (a *armed) wantTraitEconomy(t *testing.T, label, when string, action, bonus bool) {
	t.Helper()
	c := byLabel(t, a.get(t, a.master), label)
	if c.GetActionUsed() != action || c.GetBonusActionUsed() != bonus {
		t.Errorf("%s: action used %v, bonus action used %v, want %v and %v", when, c.GetActionUsed(), c.GetBonusActionUsed(), action, bonus)
	}
}

// A gnoll's bite and a panther's: the action's attack while the action is free, then the bonus action's with no
// warning, then the warning that the bonus action is used. Taking it back gives the bonus action back.
func TestTheTraitBiteOfAnNPCCostsTheBonusActionOnceTheActionIsSpent(t *testing.T) {
	t.Parallel()
	const bite, other = "basic:0", "basic:1"
	for _, tc := range []struct{ creature, name string }{{"monster:gnoll", "Gnoll"}, {"monster:panther", "Pantera"}} {
		for _, first := range []string{bite, other} {
			t.Run(tc.name+" after "+first, func(t *testing.T) {
				t.Parallel()
				wantTraitBite(t, tc.creature, tc.name, bite, first)
			})
		}
	}
}

func wantTraitBite(t *testing.T, creature, name, bite, first string) {
	t.Helper()
	a, e := multiattackFight(t, creature, name)
	if o := attackOption(a.mustOptions(t, a.master, e, name), bite); !o.GetEnabled() || o.GetBonusRule() == ruleTrait {
		t.Errorf("the bite with the action free = enabled %v, rule %v, want an attack of the action", o.GetEnabled(), o.GetBonusRule())
	}
	a.mustAttack(t, a.master, e, name, first, "Toren", d20(1))
	a.wantTraitEconomy(t, name, "after the action's attack", true, false)
	if o := attackOption(a.mustOptions(t, a.master, e, name), bite); !o.GetEnabled() || o.GetBonusRule() != ruleTrait {
		t.Errorf("the bite with the action spent = enabled %v, rule %v, want the trait's", o.GetEnabled(), o.GetBonusRule())
	}
	a.mustAttack(t, a.master, e, name, bite, "Toren", d20(1))
	a.wantTraitEconomy(t, name, "after the bonus action bite", true, true)
	_, err := a.attack(t, a.master, e, name, bite, "Toren", d20(1))
	wantMasterWarned(t, "a second bonus action bite", err, brk(ruleBonusActionUsed, 0, ""))
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	a.wantTraitEconomy(t, name, "after the undo", true, false)
	a.mustAttack(t, a.master, e, name, bite, "Toren", d20(1))
}

// A wolf has no such trait: the second bite is past the action.
func TestAnOrdinaryBiteStillSpendsTheAction(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:wolf", "Lobo")
	a.mustAttack(t, a.master, e, "Lobo", "basic:0", "Toren", d20(1))
	_, err := a.attack(t, a.master, e, "Lobo", "basic:0", "Toren", d20(1))
	wantMasterWarned(t, "a second bite", err, brk(ruleActionUsed, 0, ""))
}

// A druid's player in a panther's form is served the same, and refused the second time.
func TestTheTraitBiteOfAWildShapeCostsTheBonusAction(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	s.fight(t)
	s.mustAssume(t, s.bia, s.bri, "monster:panther")
	e := s.turnOf(t, "Sálvia") // taking the form spent this turn's action
	const bite, claw = "monster:panther#bite", "monster:panther#claw"
	s.mustAttack(t, s.bia, e, "Sálvia", claw, "Goblin", d20(1))
	if o := attackOption(s.mustOptions(t, s.bia, e, "Sálvia"), bite); !o.GetEnabled() || o.GetBonusRule() != ruleTrait {
		t.Errorf("the bite after the claw = enabled %v, rule %v, want the trait's", o.GetEnabled(), o.GetBonusRule())
	}
	s.mustAttack(t, s.bia, e, "Sálvia", bite, "Goblin", d20(1))
	s.wantTraitEconomy(t, "Sálvia", "after the bonus action bite", true, true)
	_, err := s.attack(t, s.bia, e, "Sálvia", bite, "Goblin", d20(1))
	wantBlockedBy(t, "a second bonus action bite", err, blockedBonusUsed)
}
