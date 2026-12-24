package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The reminder of what an attack's text says after the hit and the app does not do (#1637). These tests need the
// database (MEURPG_TEST_DATABASE_URL).

func (a *armed) reminders(t *testing.T) []*playv1.HitRiderOffer {
	t.Helper()
	return ridersOfKind(a.get(t, a.master), playv1.HitRiderKind_HIT_RIDER_KIND_REMINDER)
}

// landCreatureHit hits Toren with the creature's first attack and applies 5 of damage dice.
func (a *armed) landCreatureHit(t *testing.T, e *playv1.Encounter, who string) {
	t.Helper()
	res := a.mustAttack(t, a.master, e, who, "basic:0", "Toren", d20(19))
	id := res.GetPendingDamage().GetId()
	a.mustDamage(t, a.master, e, id, typedDamage(5))
	if got := a.reminders(t); len(got) != 0 {
		t.Fatalf("a reminder before the damage lands: %v", got)
	}
	if _, err := a.settle(t, a.master, e, id, true); err != nil {
		t.Fatalf("apply the damage: %v", err)
	}
}

func (a *armed) riderRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM hit_riders`).Scan(&n); err != nil {
		t.Fatalf("count the riders: %v", err)
	}
	return n
}

func TestHitReminder_AShadowsDrainReachesTheMasterAlone(t *testing.T) {
	t.Parallel()
	a, e, shadow := creatureFight(t, true, "monster:shadow", false)
	opts := a.mustOptions(t, a.master, e, shadow).GetOptions().GetAttacks()
	if len(opts) == 0 || !opts[0].GetAttack().GetTextSaysMore() {
		t.Errorf("the master's attack line = %v, want it to say its text says more", opts)
	}
	a.landCreatureHit(t, e, shadow)
	got := a.reminders(t)
	if len(got) != 1 || !strings.Contains(got[0].GetText(), "Strength score") || got[0].GetActionNamePt() == "" ||
		got[0].GetTargetId() != a.id(t, "Toren") || got[0].GetTargetAtZero() || got[0].GetNoDamage() {
		t.Fatalf("reminders = %v, want the drain's, for Toren", got)
	}
	for _, who := range []*user{a.caio, a.ana, a.bia} {
		if r := a.get(t, who).GetHitRiders(); len(r) != 0 {
			t.Errorf("a player reads %v", r)
		}
	}
	_, err := a.useRider(t, a.caio, e, got[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE)
	wantBlockedBy(t, "a player closes a reminder", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_HIT_RIDER_OVER)
	_, err = a.useRider(t, a.master, e, got[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY)
	wantCode(t, "a reminder applied", err, connect.CodeInvalidArgument)
}

// Closing a reminder is no action: no line, and the undo goes past it to the damage, which takes the reminder away.
func TestHitReminder_ClosingIsNoActionAndTheUndoOfTheHitRemovesIt(t *testing.T) {
	t.Parallel()
	a, e, shadow := creatureFight(t, true, "monster:shadow", false)
	a.landCreatureHit(t, e, shadow)
	applied := a.log(t, a.master, a.get(t, a.master)).GetUndoableEventId()
	lines := a.logLines(t, a.master, e)
	offers := a.reminders(t)
	after, err := a.useRider(t, a.master, e, offers[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE)
	if err != nil {
		t.Fatalf("close the reminder: %v", err)
	}
	if left := ridersOfKind(after, playv1.HitRiderKind_HIT_RIDER_KIND_REMINDER); len(left) != 0 {
		t.Errorf("still open: %v", left)
	}
	if got := a.logLines(t, a.master, e); got != lines {
		t.Errorf("log lines = %d, want %d", got, lines)
	}
	if got := a.log(t, a.master, after).GetUndoableEventId(); got != applied {
		t.Fatalf("the undo is of %s, want the damage %s", got, applied)
	}
	if err := a.undo(t, a.master, after, applied); err != nil {
		t.Fatalf("undo the damage: %v", err)
	}
	if n := a.riderRows(t); n != 0 {
		t.Errorf("%d rider rows after the undo, want none", n)
	}
}

func TestHitReminder_ADownedTargetHasNoCardAndTheReminderComes(t *testing.T) {
	t.Parallel()
	a, e, spider := creatureFight(t, true, "monster:giant-spider", false)
	a.hurt(t, a.toren, 1)
	a.landCreatureHit(t, e, spider)
	if cards := a.creatureOffers(t); len(cards) != 0 {
		t.Errorf("cards for a downed target: %v", cards)
	}
	if got := a.reminders(t); len(got) != 1 || !got[0].GetTargetAtZero() {
		t.Errorf("reminders = %v, want one with the target at 0", got)
	}
}

func TestHitReminder_AShadowRemindsAlsoWhenTheTargetDrops(t *testing.T) {
	t.Parallel()
	a, e, shadow := creatureFight(t, true, "monster:shadow", false)
	a.hurt(t, a.toren, 1)
	a.landCreatureHit(t, e, shadow)
	if got := a.reminders(t); len(got) != 1 || !got[0].GetTargetAtZero() {
		t.Errorf("reminders = %v, want one with the target at 0", got)
	}
}

// A card whose attack says more carries the text, and comes alone.
func TestHitReminder_ACardWithMoreTextComesAlone(t *testing.T) {
	t.Parallel()
	a, e, ghoul := creatureFight(t, true, "monster:ghoul", false)
	res := a.mustAttack(t, a.master, e, ghoul, "basic:1", "Toren", d20(19))
	a.mustDamage(t, a.master, e, res.GetPendingDamage().GetId(), typedDamage(5))
	if _, err := a.settle(t, a.master, e, res.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("apply the claws: %v", err)
	}
	cards := a.creatureOffers(t)
	if len(cards) != 1 || !strings.Contains(cards[0].GetText(), "elf or undead") || len(a.reminders(t)) != 0 {
		t.Errorf("cards = %v, reminders = %v, want the card alone with the text", cards, a.reminders(t))
	}
}

// An attack with no damage reminds on the hit, and the undo of the hit takes the reminder away.
func TestHitReminder_AnAttackWithNoDamage(t *testing.T) {
	t.Parallel()
	a, e, spider := creatureFight(t, true, "monster:giant-spider", false)
	newUndoWatch(t, a).run(t, "a web that hits", nil, func() {
		a.mustAttack(t, a.master, e, spider, spiderWeb, "Toren", d20(19))
		got := a.reminders(t)
		if len(got) != 1 || !got[0].GetNoDamage() || !strings.Contains(got[0].GetText(), "webbing") {
			t.Errorf("reminders = %v, want the web's", got)
		}
	})
	if n := a.riderRows(t); n != 0 {
		t.Errorf("%d rider rows after the undo, want none", n)
	}
}
