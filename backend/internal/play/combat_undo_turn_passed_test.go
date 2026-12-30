package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a change that passed a held turn gives the turn back too, with what the next start wrote.

// heldGoblin is the druid's fight in the first round, with a Moonbeam cast and the goblin's turn, the last of the round, ended
// and held by the save of Hold Person.
func heldGoblin(t *testing.T) (*cave, *playv1.Encounter) {
	t.Helper()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 3), nil)
	e = c.passTo(t, e, "Goblin")
	c.mustAddEffect(t, e, holdPerson, []string{"Goblin"}, c.rounds(t, 10, "Goblin"))
	c.mustEndTurnRaw(t, e)
	c.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open' AND kind = 'effect_save'`)
	return c, e
}

// theFallIsUndone takes the held goblin to 0 hit points, which passes the turn, and takes the damage back: the combat is as
// before it, and written counts what only the next start writes.
func theFallIsUndone(t *testing.T, c *cave, e *playv1.Encounter, written string) {
	t.Helper()
	w := newUndoWatch(t, c.armed)
	n := c.countOf(t, written)
	w.run(t, "a damage that passes the held turn", nil, func() {
		if _, err := c.adjustHP(t, e, "Goblin", damageHP(999)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		if got := labelOnTurn(c.get(t, c.master)); got != "Toren" {
			t.Fatalf("on turn after the damage = %q, want Toren", got)
		}
		if c.countOf(t, written) <= n {
			t.Fatalf("the next start added nothing to %q: the case is not the one under test", written)
		}
	})
	if got := labelOnTurn(c.get(t, c.master)); got != "" {
		t.Errorf("on turn after the undo = %q, want the turn held by the goblin's save", got)
	}
}

func TestUndoPassedTurn_AnEffectThatEndedAtTheNextStartComesBack(t *testing.T) {
	t.Parallel()
	c, e := heldGoblin(t)
	c.mustAddEffect(t, e, blessKey, []string{"Ogro"}, c.rounds(t, 10, "Ogro"))
	c.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = 'start_of_turn', ends_round = 2 WHERE source_key = $2`,
		c.id(t, "Toren"), blessKey)
	theFallIsUndone(t, c, e, `SELECT count(*) FROM session_events WHERE kind = 'lasting_effect_ended' AND payload->'lasting'->>'key' = '`+blessKey+`'`)
}

func TestUndoPassedTurn_AnAreaOutOfTimeAtTheNextStartComesBack(t *testing.T) {
	t.Parallel()
	c, e := heldGoblin(t)
	c.execSQL(t, `UPDATE spell_zones SET ends_round = 2`)
	theFallIsUndone(t, c, e, `SELECT count(*) FROM spell_zones WHERE ended_at IS NOT NULL`)
}

// The dragon's turn waits for its own save and for a concentration save the master asked: the answer that comes last passes
// the turn, and its undo gives the turn back and asks that save again.
func TestUndoPassedTurn_AConcentrationSaveAnsweredLast(t *testing.T) {
	t.Parallel()
	a, e, save := heldDragon(t)
	a.concentrate(t, "Toren", webSpell)
	if _, err := a.askConcentration(t, a.master, e, "Toren", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	a.h.roller.queue(19)
	if _, err := a.rollEffectSave(t, a.master, e, save.GetId(), func(r *playv1.RollEffectSaveRequest) {
		r.Roll = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}
	}); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	asked := a.concentrationSaves(t)
	if got := labelOnTurn(a.get(t, a.master)); got != "" || len(asked) != 1 {
		t.Fatalf("on turn = %q with %d concentration saves, want the turn held by one", got, len(asked))
	}
	w := newUndoWatch(t, a)

	w.run(t, "the concentration save that passes the turn", nil, func() {
		if _, err := a.resolveConcentration(t, a.master, e, asked[0], concentrationFace(20)); err != nil {
			t.Fatalf("ResolveConcentrationSave() error = %v", err)
		}
		if got := labelOnTurn(a.get(t, a.master)); got == "" {
			t.Fatal("nobody is on turn after the last answer, want the turn passed")
		}
	})
	if got := labelOnTurn(a.get(t, a.master)); got != "" {
		t.Errorf("on turn after the undo = %q, want the turn held by the save", got)
	}
}

// heldRebuke has Toren hit the tiefling and end his turn under Hold Person's save, with the tiefling hidden from his player so
// that the damage still to roll does not hold the end. The master then lands the damage, which asks the Hellish Rebuke, and
// rolls the save: the turn waits for the rebuke alone.
func heldRebuke(t *testing.T) (*armed, *playv1.Encounter, *playv1.ReactionWindow) {
	t.Helper()
	a, e := rebukeFight(t, "Toren")
	hit := a.mustAttack(t, a.master, e, "Toren", battleaxe, "Diabrete", d20(15))
	a.mustAddEffect(t, e, holdPerson, []string{"Toren"}, a.rounds(t, 10, "Toren"))
	a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, "Diabrete"))
	if _, err := a.endTurnRaw(t, a.ana, e, false); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET hidden = false WHERE id = $1`, a.id(t, "Diabrete"))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(3))
	rebuke := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE)
	save := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if rebuke == nil || save == nil {
		t.Fatalf("windows = %v, want the rebuke and Toren's save", a.windows(t, a.master))
	}
	if _, err := a.rollEffectSave(t, a.master, e, save.GetId(), effectSaveFace(20)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	if got := labelOnTurn(a.get(t, a.master)); got != "" {
		t.Fatalf("on turn = %q, want the turn held by the rebuke", got)
	}
	return a, e, rebuke
}

// The rebuke is the last question of a held turn: the answer passes the turn, and its undo gives the turn back.
func TestUndoPassedTurn_AHellishRebukeAnsweredLast(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(*playv1.AnswerReactionRequest){
		"passed": passAnswer,
		"used": func(r *playv1.AnswerReactionRequest) {
			r.Answer, r.UseRacial = playv1.ReactionChoice_REACTION_CHOICE_USE, true
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, rebuke := heldRebuke(t)
			w := newUndoWatch(t, a)
			w.run(t, "the rebuke that passes the turn", nil, func() {
				a.mustAnswer(t, a.master, e, rebuke.GetId(), answer)
				if got := labelOnTurn(a.get(t, a.master)); got == "" {
					t.Fatal("nobody is on turn after the last answer, want the turn passed")
				}
			})
			if got := labelOnTurn(a.get(t, a.master)); got != "" {
				t.Errorf("on turn after the undo = %q, want the turn held by the rebuke", got)
			}
		})
	}
}
