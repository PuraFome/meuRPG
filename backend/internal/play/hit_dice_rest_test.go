package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Hit dice are spent only at the end of a short rest the master took, until a combat begins
// (SRD 5.1, "Short Rest"). These tests need the database.
// Not covered here: the reason of the refusal of a die at full hit points.

func (a *armed) takeRest(t *testing.T, kind playv1.RestKind) {
	t.Helper()
	if _, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: kind, IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("TakeRest(%v) error = %v", kind, err)
	}
}

func (a *armed) spendDie(t *testing.T, u *user) error {
	t.Helper()
	_, err := u.resource.SpendHitDice(t.Context(), connect.NewRequest(&playv1.SpendHitDiceRequest{
		CampaignId: a.campaignID, CharacterId: a.toren.GetId(), Faces: 10, IdempotencyKey: newKey(),
		Roll: &playv1.SpendHitDiceRequest_RollInApp{RollInApp: true},
	}))
	return err
}

// dieState is Toren's hit points and spent hit dice.
type dieState struct{ hp, spent int32 }

func (a *armed) dieState(t *testing.T) dieState {
	t.Helper()
	v := a.vitals(t, a.toren)
	return dieState{v.GetHitPointsCurrent(), v.GetHitDiceUsed()}
}

// hurtToren sets Toren to 3 hit points.
func (a *armed) hurtToren(t *testing.T) dieState {
	t.Helper()
	a.correct(t, a.toren, hpIs(3))
	return a.dieState(t)
}

// wantNoShortRest has u spend a die and checks the refusal and that nothing changed.
func (a *armed) wantNoShortRest(t *testing.T, u *user) {
	t.Helper()
	before := a.hurtToren(t)
	err := a.spendDie(t, u)
	if err == nil {
		t.Errorf("SpendHitDice() accepted, want NO_SHORT_REST")
	} else {
		wantResourceBlocked(t, err, playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NO_SHORT_REST)
	}
	if got := a.dieState(t); got != before {
		t.Errorf("(hit points, dice spent) = %v, want %v unchanged", got, before)
	}
}

// wantHeals has Toren's player spend a die and checks that it heals.
func (a *armed) wantHeals(t *testing.T) {
	t.Helper()
	before := a.hurtToren(t)
	if err := a.spendDie(t, a.caio); err != nil {
		t.Fatalf("SpendHitDice() error = %v", err)
	}
	if got := a.dieState(t); got.hp <= before.hp || got.spent != before.spent+1 {
		t.Errorf("(hit points, dice spent) = %v after %v, want healed and one die spent", got, before)
	}
}

func (a *armed) fightAndEnd(t *testing.T) {
	t.Helper()
	a.endCombat(t, a.threeAndAGoblin(t))
}

func TestHitDiceWaitForTheMastersShortRest(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.wantNoShortRest(t, a.caio)
	a.takeRest(t, playv1.RestKind_REST_KIND_SHORT)
	a.wantHeals(t)
}

func TestHitDiceAreRefusedOnceTheShortRestIsOver(t *testing.T) {
	t.Parallel()
	for name, over := range map[string]func(t *testing.T, a *armed){
		"a combat began and ended": func(t *testing.T, a *armed) { t.Helper(); a.fightAndEnd(t) },
		"a long rest":              func(t *testing.T, a *armed) { t.Helper(); a.takeRest(t, playv1.RestKind_REST_KIND_LONG) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			a.takeRest(t, playv1.RestKind_REST_KIND_SHORT)
			over(t, a)
			a.wantNoShortRest(t, a.caio)
		})
	}
}

func TestTheMastersOwnSpendIsHeldToTheShortRest(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.wantNoShortRest(t, a.master)
}

// Guard: a combat that is only in setup does not end the rest.
func TestGuardACombatInSetupDoesNotEndTheShortRest(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.takeRest(t, playv1.RestKind_REST_KIND_SHORT)
	a.start(t, plan{npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3}, setup: true, theatre: true})
	a.wantHeals(t)
}

func TestAHitDieAtFullHitPointsIsRefused(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.takeRest(t, playv1.RestKind_REST_KIND_SHORT)
	before := a.dieState(t)
	if full := a.vitals(t, a.toren).GetHitPointsMax(); before.hp != full {
		t.Fatalf("Toren has %d hit points, want the maximum %d", before.hp, full)
	}
	wantCode(t, "SpendHitDice at full hit points", a.spendDie(t, a.caio), connect.CodeFailedPrecondition)
	if got := a.dieState(t); got != before {
		t.Errorf("(hit points, dice spent) = %v, want %v unchanged", got, before)
	}
}
