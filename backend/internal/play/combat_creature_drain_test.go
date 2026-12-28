package play

import (
	"fmt"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A life drain (SRD 5.1): a failed save lowers the hit point maximum by the damage taken. The app does not change the
// maximum: the master reads the number on the card, and on a reminder after the save fails (#1644). These tests need
// the database (MEURPG_TEST_DATABASE_URL).

// wantDrop checks the one offer says the maximum drops by the number.
func wantDrop(t *testing.T, what string, offers []*playv1.HitRiderOffer, lost int32) {
	t.Helper()
	want := fmt.Sprintf("máximo de pontos de vida cai %d,", lost)
	if len(offers) != 1 || !strings.Contains(offers[0].GetEffectTextPt(), want) {
		t.Fatalf("%s = %v, want one that says %q", what, offers, want)
	}
}

func TestALifeDrainLeavesTheMasterTheNumberOfTheMaximum(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		prey   string
		face   int
		failed bool
	}{
		"a failed save":  {wolfCreature, 1, true},
		"a passed save":  {wolfCreature, 20, false},
		"a resisted hit": {"monster:wight", 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, specter := preyFight(t, tc.prey, "monster:specter")
			before := byLabel(t, a.get(t, a.master), preyLabel).GetHitPointsCurrent()
			a.land(t, e, a.hitFor(t, a.master, e, specter, "basic:0", preyLabel).GetId())
			lost := before - byLabel(t, a.get(t, a.master), preyLabel).GetHitPointsCurrent()
			cards := a.creatureOffers(t)
			wantDrop(t, "the cards", cards, lost)
			a.h.roller.queue(tc.face)
			if _, err := a.useRider(t, a.master, e, cards[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY); err != nil {
				t.Fatalf("UseHitRider(apply) error = %v", err)
			}
			if got := a.get(t, a.bia).GetHitRiders(); len(got) != 0 {
				t.Errorf("the player reads the offers %v, want none", got)
			}
			if tc.failed {
				a.closeTheDrop(t, e, lost)
			} else if got := a.reminders(t); len(got) != 0 {
				t.Errorf("reminders after a passed save = %v, want none", got)
			}
		})
	}
}

// closeTheDrop checks the reminder a failed save left, closes it and checks that it is gone.
func (a *armed) closeTheDrop(t *testing.T, e *playv1.Encounter, lost int32) {
	t.Helper()
	left := a.reminders(t)
	wantDrop(t, "the reminders", left, lost)
	if _, err := a.useRider(t, a.master, e, left[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE); err != nil {
		t.Fatalf("close the reminder: %v", err)
	}
	if got := a.reminders(t); len(got) != 0 {
		t.Errorf("reminders after closing = %v, want none", got)
	}
}
