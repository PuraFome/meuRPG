package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who reads the duplicates of an attack (RN-10, RN-22) is settled when their d20 is rolled and stays with that
// attack: the answer, the log, a retry and a held roll's answer follow it. These tests need the database.

// mirrorInTheCave is the fog cave with Goblin 1 beside Toren, with Mirror Image, on its turn.
func mirrorInTheCave(t *testing.T, race string) (*fogCave, *playv1.Encounter) {
	t.Helper()
	f := newFogCaveWith(t, newCaveFrom(t, func(a *armed) {
		a.toren = mirrorToren(t, a, race)
		mirrorCasters(t, a)
	}))
	e := f.fight(t)
	f.mustMove(t, f.master, "Goblin 1", 7, 8)
	goblin := f.id(t, "Goblin 1")
	if _, err := f.master.lasting.AddLastingEffect(t.Context(), connect.NewRequest(&playv1.AddLastingEffectRequest{
		CampaignId: f.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), CatalogKey: mirrorKey,
		TargetIds: []string{goblin}, CasterId: goblin,
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: goblin},
	})); err != nil {
		t.Fatalf("AddLastingEffect() error = %v", err)
	}
	f.passTo(t, e, "Goblin 1")
	f.execSQL(t, `UPDATE combatants SET speed_ft = 60 WHERE id = $1`, goblin)
	return f, e
}

// leaveToren walks Goblin 1 out of Toren's reach, and returns Toren's offer on it.
func (f *fogCave) leaveToren(t *testing.T, col int32) *playv1.OpportunityOffer {
	t.Helper()
	f.moveOffering(t, "Goblin 1", col, 8)
	offers := f.offersOf(t, f.caio)
	if len(offers) != 1 {
		t.Fatalf("Toren's offers = %v, want the one on Goblin 1", offers)
	}
	return offers[0]
}

// wantNoReading checks Toren's player reads nothing of the duplicates in the log, and the master reads the face.
func (f *fogCave) wantNoReading(t *testing.T, e *playv1.Encounter, face int32) {
	t.Helper()
	if got := f.newestAttack(t, f.caio, e).GetDuplicateRoll(); got != nil {
		t.Errorf("Toren's player reads %v in the log, want no duplicate_roll", got)
	}
	if got := f.newestAttack(t, f.master, e).GetDuplicateRoll(); got.GetFace() != face || !got.GetStruck() {
		t.Errorf("the master reads %v, want the face %d on a duplicate", got, face)
	}
}

func TestTheDuplicatesReadingIsSettledWhenTheD20IsRolled(t *testing.T) {
	t.Parallel()
	f, e := mirrorInTheCave(t, "race:human")
	offer := f.leaveToren(t, 16) // into the dark
	f.h.roller.queue(20)
	req := &playv1.RollAttackRequest{
		CampaignId: f.campaignID, EncounterId: e.GetId(), AttackerId: f.id(t, "Toren"), AttackKey: offer.GetAttacks()[0].GetKey(),
		TargetId: f.id(t, "Goblin 1"), IdempotencyKey: newKey(), OpportunityOfferId: offer.GetId(),
	}
	d20(15)(req)
	for _, what := range []string{"the answer", "the retry"} {
		res, err := f.caio.combat.RollAttack(t.Context(), connect.NewRequest(req))
		if err != nil {
			t.Fatalf("%s: RollAttack() error = %v", what, err)
		}
		if got := res.Msg.GetRoll().GetDuplicateRoll(); got != nil {
			t.Errorf("%s: Toren's player reads %v, want no duplicate_roll", what, got)
		}
	}
	f.wantNoReading(t, e, 20)
}

func TestTheDuplicatesReadingFollowsTheAttackersPlayerWhenTheMasterRolls(t *testing.T) {
	t.Parallel()
	f, e := mirrorInTheCave(t, "race:human")
	offer := f.leaveToren(t, 16)
	res, err := f.offerAttack(t, f.master, "Toren", offer.GetAttacks()[0].GetKey(), "Goblin 1", offer.GetId(), typedBoth(20, 15))
	if err != nil {
		t.Fatalf("RollAttack() as the master error = %v", err)
	}
	wantFace(t, "the master's answer", res.GetRoll().GetDuplicateRoll(), 20, 6, true)
	f.wantNoReading(t, e, 20)
}

// The player was a reader when the d20 was rolled: the answer keeps it, whatever is in sight by then.
func TestAHeldAttackKeepsItsReadersWhenTheBearerLeavesSight(t *testing.T) {
	t.Parallel()
	f, e := mirrorInTheCave(t, "race:halfling")
	offer := f.leaveToren(t, 9)
	held, err := f.offerAttack(t, f.caio, "Toren", offer.GetAttacks()[0].GetKey(), "Goblin 1", offer.GetId(), typedBoth(14, 1))
	if err != nil || held.GetHeldRollOffer() == nil {
		t.Fatalf("the attack = %v, %v; want Lucky's question", held, err)
	}
	f.put(t, "Goblin 1", 16, 8)
	if _, err := f.answerLucky(t, f.caio, e, held.GetHeldRollOffer().GetHoldId(), rerollTyped(15)); err != nil {
		t.Fatalf("AnswerLucky() error = %v", err)
	}
	got := f.newestAttack(t, f.caio, e).GetDuplicateRoll()
	wantFace(t, "after the answer", got, 14, 6, true)
	wantStruck(t, "after the answer", got, true, true, 2)
}

// The player was no reader when the d20 was rolled: the answer does not make one of them.
func TestAHeldAttackKeepsItsReadersWhenTheBearerComesIntoSight(t *testing.T) {
	t.Parallel()
	f, e := mirrorInTheCave(t, "race:halfling")
	offer := f.leaveToren(t, 16)
	f.h.roller.queue(20)
	held, err := f.offerAttack(t, f.caio, "Toren", offer.GetAttacks()[0].GetKey(), "Goblin 1", offer.GetId(), d20(1))
	if err != nil || held.GetHeldRollOffer() == nil {
		t.Fatalf("the attack = %v, %v; want Lucky's question", held, err)
	}
	f.put(t, "Goblin 1", 9, 8)
	out, err := f.answerLucky(t, f.caio, e, held.GetHeldRollOffer().GetHoldId(), rerollTyped(15))
	if err != nil {
		t.Fatalf("AnswerLucky() error = %v", err)
	}
	if got := out.GetAttack().GetRoll().GetDuplicateRoll(); got != nil {
		t.Errorf("Toren's player reads %v in the answer, want no duplicate_roll", got)
	}
	f.wantNoReading(t, e, 20)
}
