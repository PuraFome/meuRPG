package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// The undo of a used Hellish Rebuke: two presses when the aggressor's save is the master's, one when the app rolls it
// at once. These tests need the database.

func pactPayment(r *playv1.AnswerReactionRequest) { r.Slot = &playv1.SpellSlot{Level: 2, Pact: true} }

func legacyPayment(r *playv1.AnswerReactionRequest) { r.UseRacial = true }

func TestARebukeIsUndoneInTwoSteps(t *testing.T) {
	t.Parallel()
	warlock := func(t *testing.T) (*armed, *playv1.Encounter) {
		t.Helper()
		return reactorFight(t, pactWarlock)
	}
	for _, tt := range []struct {
		name  string
		fight func(t *testing.T) (*armed, *playv1.Encounter)
		pay   func(*playv1.AnswerReactionRequest)
		save  int32
		fire  []int // the Goblin has 7 hit points
		hit   func(*playv1.RollAttackRequest)
		done  func(*testing.T, *armed) bool // what the answers did, or the row tests nothing
	}{
		{"a pact slot, the save failed", warlock, pactPayment, 1, []int{1, 1, 1}, d20(15), nil},
		{"the Infernal Legacy, the save made", func(t *testing.T) (*armed, *playv1.Encounter) {
			t.Helper()
			return reactorFight(t, tieflingFighter)
		}, legacyPayment, 20, []int{1, 1, 1}, d20(15), nil},
		{"the aggressor concentrates and survives", func(t *testing.T) (*armed, *playv1.Encounter) {
			t.Helper()
			a, e := warlock(t)
			a.concentrate(t, "Goblin", webSpell)
			return a, e
		}, pactPayment, 1, []int{1, 1, 1}, d20(15), func(t *testing.T, a *armed) bool {
			t.Helper()
			return a.windowOf(t, a.master, concentrationSaveKind) != nil
		}},
		{"the aggressor felled, its concentration ended", func(t *testing.T) (*armed, *playv1.Encounter) {
			t.Helper()
			a, e := warlock(t)
			a.concentrate(t, "Goblin", webSpell)
			return a, e
		}, pactPayment, 1, []int{8, 9, 7}, d20(15), func(t *testing.T, a *armed) bool {
			t.Helper()
			return byLabel(t, a.get(t, a.master), "Goblin").GetDefeated() && a.concentrationAs(t, a.master, "Goblin") == ""
		}},
		{"the cast ended the caster's Invisibility", func(t *testing.T) (*armed, *playv1.Encounter) {
			t.Helper()
			a, e := warlock(t)
			a.veilByHand(t, e, "Reator", "Brisa")
			return a, e
		}, pactPayment, 1, []int{1, 1, 1}, disadvantage(15), func(t *testing.T, a *armed) bool { // the Goblin does not see Reator
			t.Helper()
			a.wantVeil(t, "Reator", veilKey, false) // fails by itself
			return true
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, e := tt.fight(t)
			w := newUndoWatch(t, a)
			var before []string
			strike := rebukeStrikeWith(tt.hit)
			player, window := strike(t, a, e, func() { before = w.picture(t) })
			asked := w.picture(t)
			var atSave []string
			answer := func() {
				a.mustAnswer(t, player, e, window, useWith(tt.pay))
				atSave = w.picture(t)
				a.h.roller.queue(tt.fire...)
				a.mustAnswer(t, a.master, e, window, typedAnswer(tt.save))
			}
			same := func(when string, want []string) {
				t.Helper()
				if d := withoutClosedSaves(want, w.picture(t)); len(d) != 0 {
					t.Errorf("%s: the difference = %q, want none", when, d)
				}
			}
			answer()
			if tt.done != nil && !tt.done(t, a) {
				t.Error("the answers did not do what the row is about")
			}
			a.undoLast(t, e)
			same("the save taken back", atSave)
			// Rolled again and taken back again, then the cast too.
			a.h.roller.queue(tt.fire...)
			a.mustAnswer(t, a.master, e, window, typedAnswer(tt.save))
			a.undoLast(t, e)
			same("the second save taken back", atSave)
			a.undoLast(t, e)
			same("the cast taken back", asked)
			answer()
			a.undoLast(t, e)
			a.undoLast(t, e)
			same("cast again and taken back", asked)
			// Then the damage that asked the question, which leaves the fight as when it was never answered.
			a.undoLast(t, e)
			want := undoneWithNoPass(t, passCase{name: tt.name, fight: tt.fight, strike: strike})
			if got := withoutClosedSaves(before, w.picture(t)); !slices.Equal(acrossFights(got), acrossFights(want)) {
				t.Errorf("after the damage's undo, the difference from before it = %q, want %q", got, want)
			}
		})
	}
}

// withoutClosedSaves is the difference without the rows of the concentration saves closed in the picture after: the undo of a
// damage closes the save it asked, and the row stays (closeDamageWindows).
func withoutClosedSaves(before, after []string) []string {
	return slices.DeleteFunc(difference(before, after), func(l string) bool {
		row := pictureRow(undotest.PathOf(l))
		return slices.Contains(after, row+".kind=concentration_save") && slices.Contains(after, row+".closed_reason=trigger_gone")
	})
}

// The aggressor is a player's character: the app rolls the save at once, and one press takes all of it back. The
// caster is an NPC, whose Infernal Legacy is counted on the combatant.
func TestARebukeRolledAtOnceIsUndoneInOnePress(t *testing.T) {
	t.Parallel()
	a, e := rebukeFight(t, "Pipo")
	w := newUndoWatch(t, a)
	hit := a.mustAttack(t, a.master, e, "Pipo", battleaxe, "Diabrete", d20(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(3))
	window := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE).GetId()
	asked := w.picture(t)
	for i := range 2 {
		a.h.roller.queue(10, 5, 5, 5)
		a.mustAnswer(t, a.master, e, window, useWith(legacyPayment))
		if i == 1 { // the master applies the fire on Pipo, and takes that back by its own undo
			a.applyAndUndoTheFire(t, e)
		}
		a.undoLast(t, e)
		// A count given back stays as 0 on the combatant and on the NPC's own row, as an NPC's slot does (deltaNPCCastZero).
		want := []string{
			"+ db/combatants[#].slots_used.res:infernal_legacy_hellish_rebuke=0",
			"+ db/npc_spell_use[.character_id=#,.creature_spent={},.slots_used.res:infernal_legacy_hellish_rebuke=0]={}",
			"- db/combatants[#].slots_used={}",
		}
		if d := unnumbered(difference(asked, w.picture(t))); !slices.Equal(d, want) {
			t.Errorf("answer %d taken back: the difference = %q, want %q", i+1, d, want)
		}
	}
}

// applyAndUndoTheFire applies the Rebuke's waiting damage on a player's character, and undoes that.
func (a *armed) applyAndUndoTheFire(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	var fire string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT id FROM pending_damages WHERE encounter_id = $1 AND attack_key = $2`, e.GetId(), spellHellishRebuke).Scan(&fire); err != nil {
		t.Fatalf("find the fire: %v", err)
	}
	if _, err := a.settle(t, a.master, e, fire, true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	a.undoLast(t, e)
}

// The cast's event has no line while the save waits: its undo is offered on the newest line, after the cast and after
// the save was taken back.
func TestARebukeWaitingForItsSaveIsOfferedOnOneLineOfTheMastersLog(t *testing.T) {
	t.Parallel()
	a, e := rebukeCast(t)
	offered := func(when string) {
		t.Helper()
		if got := offeredLines(t, a, a.master, e); len(got) != 1 {
			t.Errorf("%s: lines offering the undo = %v, want one", when, got)
		}
	}
	offered("after the cast")
	window := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE).GetId()
	a.h.roller.queue(1, 1, 1)
	a.mustAnswer(t, a.master, e, window, typedAnswer(1))
	a.undoLast(t, e)
	offered("the save taken back")
}

// Hit points changed since by something that left no event: the undo of the save is refused.
func TestTheUndoOfARebukeIsRefusedWhenHitPointsChangedSince(t *testing.T) {
	t.Parallel()
	a, e := rebukeCast(t)
	window := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE).GetId()
	a.h.roller.queue(1, 1, 1)
	a.mustAnswer(t, a.master, e, window, typedAnswer(1))
	a.execSQL(t, `UPDATE combatants SET hp_current = hp_current - 1 WHERE id = $1`, a.id(t, "Goblin"))
	err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId())
	wantBlockedBy(t, "the undo of the save", err, blockedUndoTargetChanged)
}
