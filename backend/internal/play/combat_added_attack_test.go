package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The attack a table creature adds beside its base's takes the whole action (#1914). The cannon is an animated armor
// (two slams with one Multiattack) with a ranged attack of its own. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

const codeActionUsed = rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ACTION_USED

// wantAttackCodes fails unless the turn options u reads for the combatant give these attacks these reasons, codeNone
// for one that is enabled.
func (a *armed) wantAttackCodes(t *testing.T, u *user, label, when string, want map[string]rulesv1.DisabledReasonCode) {
	t.Helper()
	got := map[string]rulesv1.DisabledReasonCode{}
	for _, o := range a.mustOptions(t, u, a.get(t, a.master), label).GetOptions().GetAttacks() {
		got[o.GetAttack().GetKey()] = o.GetReason().GetCode()
		if o.GetEnabled() != (o.GetReason().GetCode() == codeNone) {
			t.Errorf("%s: %s is enabled %v with the reason %v", when, o.GetAttack().GetKey(), o.GetEnabled(), o.GetReason())
		}
	}
	for key, code := range want {
		if c, ok := got[key]; !ok || c != code {
			t.Errorf("%s: %s = %v (listed %v), want %v", when, key, c, ok, code)
		}
	}
}

// wantWholeAction fails unless the options of the combatant say the whole action for the added attack alone.
func (a *armed) wantWholeAction(t *testing.T, u *user, label, added string) {
	t.Helper()
	for _, o := range a.mustOptions(t, u, a.get(t, a.master), label).GetOptions().GetAttacks() {
		if key := o.GetAttack().GetKey(); o.GetWholeAction() != (key == added) {
			t.Errorf("%s: whole_action = %v", key, o.GetWholeAction())
		}
	}
}

// miss is the cannon's attack with a natural 1, so that no damage waits.
func (c *ordered) miss(t *testing.T, u *user, key string) error {
	t.Helper()
	c.h.roller.queue(1)
	_, err := c.attack(t, u, c.get(t, c.master), "Canhão", key, "Goblin", func(r *playv1.RollAttackRequest) {
		r.Roll = &playv1.RollAttackRequest_RollInApp{RollInApp: true}
	})
	return err
}

func (c *ordered) undoTheLast(t *testing.T) {
	t.Helper()
	e := c.get(t, c.master)
	if err := c.undo(t, c.master, e, c.log(t, c.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
}

// The commanded creature's own attack is the whole action: no second one and no slam after it, and the undo reopens.
func TestAnAddedAttackOfACommandedCreatureIsOnceATurn(t *testing.T) {
	t.Parallel()
	c := newOrdered(t, true)
	shot, slam := c.shotKey(t), c.cannonKey+"#slam"
	both := func(code rulesv1.DisabledReasonCode) map[string]rulesv1.DisabledReasonCode {
		return map[string]rulesv1.DisabledReasonCode{shot: code, slam: code}
	}
	c.wantAttackCodes(t, c.ana, "Canhão", "before", both(codeNone))
	c.wantWholeAction(t, c.ana, "Canhão", shot)
	if err := c.miss(t, c.ana, shot); err != nil {
		t.Fatalf("the added attack: %v", err)
	}
	c.wantAttackCodes(t, c.ana, "Canhão", "after the added attack", both(codeDone))
	wantBlockedBy(t, "a second added attack", c.miss(t, c.ana, shot), blockedAction)
	wantBlockedBy(t, "a slam after the added attack", c.miss(t, c.ana, slam), blockedAction)
	for _, key := range []string{shot, slam} {
		_, err := c.attack(t, c.master, c.get(t, c.master), "Canhão", key, "Goblin", d20(1))
		wantMasterWarned(t, "the master after the added attack", err, brk(ruleActionUsed, 0, ""))
	}
	c.undoTheLast(t)
	c.wantAttackCodes(t, c.ana, "Canhão", "after the undo", both(codeNone))
	if err := c.miss(t, c.ana, shot); err != nil {
		t.Fatalf("the added attack after the undo: %v", err)
	}
}

// The base's Multiattack still makes its two slams, and the first one closes the added attack.
func TestAMultiattackOfACommandedCreatureClosesItsAddedAttack(t *testing.T) {
	t.Parallel()
	c := newOrdered(t, true)
	shot, slam := c.shotKey(t), c.cannonKey+"#slam"
	if err := c.miss(t, c.ana, slam); err != nil {
		t.Fatalf("the first slam: %v", err)
	}
	c.wantAttackCodes(t, c.ana, "Canhão", "after a slam", map[string]rulesv1.DisabledReasonCode{slam: codeNone, shot: codeActionUsed})
	wantBlockedBy(t, "the added attack after a slam", c.miss(t, c.ana, shot), blockedAction)
	_, err := c.attack(t, c.master, c.get(t, c.master), "Canhão", shot, "Goblin", d20(1))
	wantMasterWarned(t, "the master's added attack after a slam", err, brk(ruleActionUsed, 0, ""))
	if err := c.miss(t, c.ana, slam); err != nil {
		t.Fatalf("the second slam: %v", err)
	}
	wantBlockedBy(t, "the added attack after both slams", c.miss(t, c.ana, shot), blockedAction)
	c.undoTheLast(t)
	c.undoTheLast(t)
	c.wantAttackCodes(t, c.ana, "Canhão", "after the undos", map[string]rulesv1.DisabledReasonCode{slam: codeNone, shot: codeNone})
}

// The master's own copy of the creature is an NPC with a basic sheet: the same rule.
func TestAnAddedAttackOfAnNPCMadeFromATableCreatureIsOnceATurn(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	key := createCannonEntry(t, a, &rulesv1.CreateTableEntryRequest{Body: &rulesv1.CreateTableEntryRequest_TableCreature{TableCreature: cannonEntry()}})
	e := a.monsterSetup(t, true)
	a.h.roller.queue(20)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = key, 1, "Torre", new(false)
	})
	e = a.begin(t, a.get(t, a.master))
	const slam, shot = "basic:0", "basic:1"
	both := func(code rulesv1.DisabledReasonCode) map[string]rulesv1.DisabledReasonCode {
		return map[string]rulesv1.DisabledReasonCode{slam: code, shot: code}
	}
	past := brk(ruleActionUsed, 0, "")

	a.wantWholeAction(t, a.master, "Torre", shot)
	a.mustAttack(t, a.master, e, "Torre", shot, "Toren", d20(1))
	a.wantAttackCodes(t, a.master, "Torre", "after the added attack", both(codeActionUsed))
	for _, key := range []string{shot, slam} {
		_, err := a.attack(t, a.master, e, "Torre", key, "Toren", d20(1))
		wantMasterWarned(t, "an attack after the added one", err, past)
	}
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	a.wantAttackCodes(t, a.master, "Torre", "after the undo", both(codeNone))

	a.mustAttack(t, a.master, e, "Torre", slam, "Toren", d20(1))
	a.wantAttackCodes(t, a.master, "Torre", "after a slam", map[string]rulesv1.DisabledReasonCode{slam: codeNone, shot: codeActionUsed})
	_, err := a.attack(t, a.master, e, "Torre", shot, "Toren", d20(1))
	wantMasterWarned(t, "the added attack after a slam", err, past)
	a.mustAttack(t, a.master, e, "Torre", slam, "Toren", d20(1))
	if left := a.attacksLeft(t, e, "Torre"); left != 0 {
		t.Errorf("attacks left after both slams = %d, want 0", left)
	}
}

// The extra action of Haste takes one weapon attack, the added one too (SRD 5.1, Haste).
func TestAnAddedAttackIsTheOneOfTheExtraActionOfHaste(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	key := createCannonEntry(t, a, &rulesv1.CreateTableEntryRequest{Body: &rulesv1.CreateTableEntryRequest_TableCreature{TableCreature: cannonEntry()}})
	e := a.monsterSetup(t, true)
	a.h.roller.queue(20)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = key, 1, "Torre", new(false)
	})
	e = a.begin(t, a.get(t, a.master))
	a.mustAddEffect(t, e, "spell:haste", []string{"Torre"}, a.rounds(t, 1, "Torre"))
	a.mustAttack(t, a.master, e, "Torre", "basic:1", "Toren", func(r *playv1.RollAttackRequest) { d20(1)(r); useExtra(r) })
	a.wantAttackCodes(t, a.master, "Torre", "after the extra action", map[string]rulesv1.DisabledReasonCode{"basic:0": codeNone, "basic:1": codeNone})
}
