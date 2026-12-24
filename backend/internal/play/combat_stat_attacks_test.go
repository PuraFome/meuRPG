package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// An attack of a stat block that never fit on the NPC's sheet (#1034) is a whole attack: every reader of an attack
// knows it by the key of its action. These tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	pitFiendTail  = "monster:pit-fiend#tail"
	tarrasqueTail = "monster:tarrasque#tail"
	snakeBite     = "monster:flying-snake#bite"
	tigerBow       = "monster:weretiger-hybrid#tigerBow"
)

// The Multiattack counts it: one of the four attacks of the pit fiend's action.
func TestStatAttack_CountsInTheMultiattack(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:pit-fiend", false)
	options := a.mustOptions(t, a.master, e, who).GetOptions()
	if i := slices.IndexFunc(options.GetAttacks(), attackKeyed(pitFiendTail)); i < 0 || !options.GetAttacks()[i].GetEnabled() {
		t.Fatalf("the master's attacks = %v, want the Tail enabled", options.GetAttacks())
	}
	a.mustAttack(t, a.master, e, who, pitFiendTail, "Toren", d20(1))
	left := a.mustOptions(t, a.master, a.get(t, a.master), who).GetOptions().GetEconomy().GetAttacksLeft()
	if got := a.attacksOf(t, who); got != 1 || left != 3 {
		t.Errorf("after the Tail: %d attacks made, %d left, want 1 and 3", got, left)
	}
}

// Its limit is spent and refused as any other action's: a spider's Web.
func TestStatAttack_SpendsItsLimit(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:giant-spider", false)
	a.mustAttack(t, a.master, e, who, spiderWeb, "Toren", d20(1))
	if got := a.spentOf(t, a.id(t, who))[spentRechargePrefix+spiderWeb]; got != 1 {
		t.Fatalf("after the Web %d spent, want 1", got)
	}
	a.h.roller.queue(1) // the Recharge roll at the turn start fails
	e = a.ownTurnAgain(t, e, who)
	_, err := a.attack(t, a.master, e, who, spiderWeb, "Toren", d20(1))
	wantBlockedBy(t, "RollAttack(Web again)", err, recharging)
}

// An NPC carries no ammunition, so an added ranged attack spends none.
func TestStatAttack_SpendsNoAmmunition(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:weretiger-hybrid", false)
	options := a.mustOptions(t, a.master, e, who).GetOptions()
	i := slices.IndexFunc(options.GetAttacks(), attackKeyed(tigerBow))
	if i < 0 || options.GetAttacks()[i].GetAttack().GetAmmunitionKey() != "" {
		t.Fatalf("the master's attacks = %v, want the Longbow with no ammunition", options.GetAttacks())
	}
	a.mustAttack(t, a.master, e, who, tigerBow, "Toren", d20(1))
	if got := a.countEvents(t, eventAmmunitionSpent); got != 0 {
		t.Errorf("%d pieces of ammunition spent, want none", got)
	}
}

// The other parts of its damage are parts of the one pending damage.
func TestStatAttack_RollsItsOtherParts(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:flying-snake", false)
	pending := a.hitFor(t, a.master, e, who, snakeBite, "Toren")
	keys := []string{}
	for _, p := range pending.GetParts() {
		keys = append(keys, p.GetKey())
	}
	if !slices.Contains(keys, planPartKey(1)) {
		t.Errorf("the parts of the bite = %v, want its poison", keys)
	}
}

// Its rider is offered on the hit.
func TestStatAttack_OffersItsRider(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:tarrasque", false)
	a.land(t, e, a.hitFor(t, a.master, e, who, tarrasqueTail, "Toren").GetId())
	a.wantCreatureOffer(t, who, "Toren", wantedRider{action: tarrasqueTail, saveDC: 20, condition: "condition:prone"})
}

// It is made as a reaction, and the reaction is spent.
func TestStatAttack_IsMadeAsAReaction(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:tarrasque", false)
	e = a.passTo(t, e, "Toren")
	a.mustAttackAsReaction(t, e, who, tarrasqueTail, "Toren")
	if !byLabel(t, a.get(t, a.master), who).GetReactionUsed() {
		t.Error("the reaction is not spent")
	}
}

// It is readied, and fired.
func TestStatAttack_IsReadied(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:pit-fiend", false)
	a.mustReady(t, a.master, &playv1.ReadyActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, who), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: pitFiendTail, TargetCombatantId: a.id(t, "Toren"),
	})
	e = a.mustEndTurn(t, a.master, e)
	w := a.mustFire(t, e, who)
	if tr := w.GetTrigger(); tr.GetActionKey() != pitFiendTail || tr.GetActionNamePt() == "" {
		t.Errorf("the master's trigger = %v, want the Tail by name", tr)
	}
	a.mustAnswer(t, a.master, e, w.GetId(), useTyped(1))
	if !byLabel(t, a.get(t, a.master), who).GetReactionUsed() {
		t.Error("the reaction is not spent")
	}
}

// attackKeyed finds the option of the attack with the key.
func attackKeyed(key string) func(*rulesv1.AttackOption) bool {
	return func(o *rulesv1.AttackOption) bool { return o.GetAttack().GetKey() == key }
}
