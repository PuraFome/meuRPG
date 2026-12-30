package play

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" takes back the answer to an effect's saving throw: the question waits again, what the answer did goes
// and what its roll spent comes back.

const kindEffectSave = playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE

func skipEffectSave(r *playv1.RollEffectSaveRequest) {
	r.Roll = &playv1.RollEffectSaveRequest_Skip{Skip: true}
}

// mustSave answers the first effect save the user reads.
func (a *armed) mustSave(t *testing.T, u *user, e *playv1.Encounter, set func(*playv1.RollEffectSaveRequest)) {
	t.Helper()
	w := a.windowOf(t, u, kindEffectSave)
	if w == nil {
		t.Fatalf("windows = %v, want an effect's save", a.windows(t, u))
	}
	if _, err := a.rollEffectSave(t, u, e, w.GetId(), set); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
}

// goblinSaving has the effects on the Goblin and ends its turn under watch, so that their saves wait. before is the picture from
// before that end.
func goblinSaving(t *testing.T, effects ...string) (a *armed, e *playv1.Encounter, w *undoWatch, before []string) {
	t.Helper()
	a, e = turnsFight(t)
	for _, key := range effects {
		a.mustAddEffect(t, e, key, []string{"Goblin"}, a.rounds(t, 10, "Goblin"))
	}
	a.passTo(t, e, "Goblin")
	w = newUndoWatch(t, a)
	before = w.picture(t)
	a.mustEndTurnRaw(t, e)
	if n := a.openSaves(t); n != len(effects) {
		t.Fatalf("saves waiting = %d, want %d", n, len(effects))
	}
	return a, e, w, before
}

func TestUndoEffectSave_TheAnswerThatPassesTheTurnGoesBackThenTheEnd(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(*playv1.RollEffectSaveRequest){
		"the save made": effectSaveFace(20), "the save failed": effectSaveFace(1), "the master's skip": skipEffectSave,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, w, before := goblinSaving(t, holdPerson)
			w.run(t, "the answer", nil, func() {
				a.mustSave(t, a.master, e, answer)
				if got := labelOnTurn(a.get(t, a.master)); got == "" {
					t.Fatal("nobody is on turn after the answer, want the turn passed")
				}
			})
			if got := labelOnTurn(a.get(t, a.master)); got != "" || a.openSaves(t) != 1 {
				t.Errorf("on turn = %q with %d saves after the undo, want the turn held by one", got, a.openSaves(t))
			}
			theLastEndGoesBack(t, a, e, w, before)
		})
	}
}

func TestUndoEffectSave_TwoQuestionsOfOneEndGoBackInTheOtherOrder(t *testing.T) {
	t.Parallel()
	a, e, w, before := goblinSaving(t, holdPerson, laughterKey)
	w.run(t, "the first answer, with another question open", nil, func() {
		a.mustSave(t, a.master, e, effectSaveFace(20))
		if got := labelOnTurn(a.get(t, a.master)); got != "" {
			t.Fatalf("on turn = %q, want the turn held by the other save", got)
		}
	})
	a.mustSave(t, a.master, e, effectSaveFace(20))
	a.mustSave(t, a.master, e, effectSaveFace(20))
	if got := labelOnTurn(a.get(t, a.master)); got == "" {
		t.Fatal("nobody is on turn after both answers, want the turn passed")
	}
	for i := range 2 {
		a.undoLast(t, e)
		if got := a.openSaves(t); got != i+1 {
			t.Errorf("saves waiting after %d undos = %d", i+1, got)
		}
	}
	theLastEndGoesBack(t, a, e, w, before)
}

func TestUndoEffectSave_AnAnswerThatClosedTheOtherQuestionOfItsEffectOpensBoth(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	a.mustAddEffect(t, e, laughterKey, []string{"Toren"}, a.rounds(t, 10, "Toren"))
	w := newUndoWatch(t, a)
	a.mustEndTurnRaw(t, e)
	if _, err := a.adjustHP(t, e, "Toren", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if n := a.openSaves(t); n != 2 {
		t.Fatalf("saves waiting = %d, want the end's and the damage's", n)
	}
	w.run(t, "the save made", nil, func() {
		a.mustSave(t, a.master, e, effectSaveFace(20))
		if n := a.openSaves(t); n != 0 {
			t.Fatalf("saves waiting = %d, want none: the effect ended", n)
		}
	})
	if n := a.openSaves(t); n != 2 {
		t.Errorf("saves waiting after the undo = %d, want 2", n)
	}
}

func TestUndoEffectSave_ThePlayerAnswersAgain(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	a.mustAddEffect(t, e, holdPerson, []string{"Toren"}, a.rounds(t, 10, "Toren"))
	a.mustEndTurnRaw(t, e)
	w := newUndoWatch(t, a)
	w.run(t, "the player's answer", nil, func() { a.mustSave(t, a.caio, e, effectSaveFace(20)) })
	if a.windowOf(t, a.caio, kindEffectSave) == nil {
		t.Fatalf("the player's windows = %v, want the save again", a.windows(t, a.caio))
	}
	a.mustSave(t, a.caio, e, effectSaveFace(20))
}

// A save at the start of the turn that failed restrains: the undo takes the restraint and its line away.
func TestUndoEffectSave_AStartSaveFailedGoesBack(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	a.mustAddEffect(t, e, webSpell, []string{"Pensantus"}, a.rounds(t, 10, "Goblin"))
	a.mustEndTurnRaw(t, e)
	w := newUndoWatch(t, a)
	w.run(t, "the failed save", nil, func() {
		a.mustSave(t, a.master, e, effectSaveFace(1))
		a.wantWritten(t, `SELECT count(*) FROM combatant_states WHERE source_key = 'effect:web-restrained'`)
	})
	if n := a.openSaves(t); n != 1 {
		t.Errorf("saves waiting after the undo = %d, want 1", n)
	}
}

func TestUndoEffectSave_TheLegendaryResistanceComesBack(t *testing.T) {
	t.Parallel()
	a, e, window := heldDragon(t)
	w := newUndoWatch(t, a)
	w.run(t, "the save made a success", nil, func() {
		if _, err := a.rollEffectSave(t, a.master, e, window.GetId(), resisting(effectSaveFace(1))); err != nil {
			t.Fatalf("RollEffectSave() error = %v", err)
		}
		if n := a.resistanceSpent(t); n != 1 {
			t.Fatalf("spent = %d, want 1", n)
		}
	})
	if n := a.resistanceSpent(t); n != 0 {
		t.Errorf("spent after the undo = %d, want 0", n)
	}
}

func TestUndoEffectSave_TheInspirationComesBack(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	f := favorFightOf(t, a, e)
	a.mustAddEffect(t, e, holdPerson, []string{"Toren"}, a.rounds(t, 10, "Toren"))
	a.passTo(t, e, "Toren")
	f.give(t, a.toren)
	a.mustEndTurnRaw(t, e)
	w := newUndoWatch(t, a)
	before := w.picture(t)
	a.h.roller.queue(20, 20)
	a.mustSave(t, a.caio, e, func(r *playv1.RollEffectSaveRequest) {
		r.Roll, r.SpendFavor = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}, true
	})
	if n := f.rows(t); n != 0 {
		t.Fatalf("Inspiration rows = %d after the roll, want it spent", n)
	}
	a.undoLast(t, e)
	if n := f.rows(t); n != 1 {
		t.Errorf("Inspiration rows = %d after the undo, want the one that was spent back", n)
	}
	// It comes back as a row of its own.
	rest := slices.DeleteFunc(difference(before, w.picture(t)), func(l string) bool { return strings.Contains(l, "db/character_favor[") })
	if len(rest) != 0 {
		t.Errorf("after the undo the picture differs: %v", rest)
	}
}
