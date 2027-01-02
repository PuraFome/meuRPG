package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An opportunity attack that was answered with an attack holds the mover's turn until its damage is applied or
// discarded (MR-034, RN-21): the mover's player reads the wait until then. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// goblinStrikes has the master offer Toren leaving the Goblin's reach and answer for the goblin with a die.
func goblinStrikes(t *testing.T, face int32) (a *armed, e *playv1.Encounter, pendingID string) {
	t.Helper()
	a = newArmed(t)
	e = a.threeAndAGoblin(t)
	offerID := a.mustOffer(t, e, "Toren", "Goblin").GetOpportunityOfferId()
	a.wantMoverWaits(t, "while the offer is unanswered")
	offers := a.get(t, a.master).GetOpportunityOffers()
	hit, err := a.attackWithOffer(t, a.master, e, "Goblin", offers[0].GetAttacks()[0].GetKey(), "Toren", offerID, d20(face))
	if err != nil {
		t.Fatalf("the opportunity attack error = %v", err)
	}
	return a, e, hit.GetPendingDamage().GetId()
}

// wantMoverWaits wants Toren's player to read the wait, with no window, and the others to read nothing of it.
func (a *armed) wantMoverWaits(t *testing.T, when string) {
	t.Helper()
	got := a.get(t, a.caio)
	if w := got.GetReactionWait(); w.GetTitlePt() != "Esperando o mestre" || len(got.GetReactionWindows()) != 0 {
		t.Errorf("%s: Toren's player reads the wait %v and the windows %v, want only \"Esperando o mestre\"", when, w, got.GetReactionWindows())
	}
	a.wantNoWaitFor(t, when, a.ana, a.bia)
}

func (a *armed) wantNoWaitFor(t *testing.T, when string, users ...*user) {
	t.Helper()
	for _, u := range users {
		if got := a.get(t, u); got.GetReactionWait() != nil || len(got.GetReactionWindows()) != 0 {
			t.Errorf("%s: a reader that does not wait reads the wait %v and the windows %v", when, got.GetReactionWait(), got.GetReactionWindows())
		}
	}
}

func TestOfferDamageWait_TheMoverReadsItUntilTheDamageEnds(t *testing.T) {
	t.Parallel()
	for name, apply := range map[string]bool{"applied": true, "discarded": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, id := goblinStrikes(t, 19)
			_, err := a.endTurn(t, a.caio, e, false)
			wantBlockedBy(t, "EndTurn with the damage open", err, reasonOpportunityPending)
			a.wantMoverWaits(t, "with the damage to roll")
			a.wantNoWaitFor(t, "with the damage to roll", a.master)

			// The two states an attack of the goblin does not reach, set by hand: the wait reads the status alone.
			a.execSQL(t, `UPDATE pending_damages SET status = 'awaiting_group_sum', awaited_damage_type_key = 'damage-type:piercing' WHERE id = $1`, id)
			a.wantMoverWaits(t, "with a sum owed")
			a.execSQL(t, `UPDATE pending_damages SET status = 'awaiting_reaction', awaited_damage_type_key = '' WHERE id = $1`, id)
			a.wantMoverWaits(t, "awaiting a reaction")
			a.execSQL(t, `UPDATE pending_damages SET status = 'awaiting_roll' WHERE id = $1`, id)

			a.mustDamage(t, a.master, e, id, typedDamage(3))
			a.wantMoverWaits(t, "rolled and not applied")
			a.wantNoWaitFor(t, "rolled and not applied", a.master)

			if _, err := a.settle(t, a.master, e, id, apply); err != nil {
				t.Fatalf("settle the damage: %v", err)
			}
			a.wantNoWaitFor(t, "after the damage ended", a.master, a.caio, a.ana, a.bia)
		})
	}
}

func TestOfferDamageWait_AMissLeavesNoWait(t *testing.T) {
	t.Parallel()
	a, _, _ := goblinStrikes(t, 1)
	a.wantNoWaitFor(t, "after a miss", a.master, a.caio, a.ana, a.bia)
}

// The reactor's player is not told either: the goblin leaves Toren's reach and Toren's player strikes it.
func TestOfferDamageWait_TheReactorsPlayerReadsNothing(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.passTo(t, e, "Goblin")
	offerID := a.mustOffer(t, e, "Goblin", "Toren").GetOpportunityOfferId()
	if _, err := a.attackWithOffer(t, a.caio, e, "Toren", battleaxe, "Goblin", offerID, d20(19)); err != nil {
		t.Fatalf("the opportunity attack error = %v", err)
	}
	a.wantNoWaitFor(t, "with the damage to roll", a.master, a.caio, a.ana, a.bia)
}
