package play

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The undo of an answered concentration save: the first "Desfazer" opens the question again and gives back what the
// answer ended and spent, the next takes back what asked the save. These tests need the database.

const concentrationSaveKind = playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE

// answeredScene is a fight ready for what asks a concentration save.
type answeredScene struct {
	a *armed
	e *playv1.Encounter
	// ask opens the question, answer answers it, and spent says what the answer ended or spent is gone.
	ask, answer func(t *testing.T)
	spent       func(t *testing.T) bool
}

// send answers the open save as u.
func (s *answeredScene) send(t *testing.T, u *user, set func(*playv1.ResolveConcentrationSaveRequest)) *playv1.ResolveConcentrationSaveResponse {
	t.Helper()
	res, err := s.a.resolveConcentration(t, u, s.e, s.a.windowOf(t, s.a.master, concentrationSaveKind).GetId(), set)
	if err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	return res
}

func (s *answeredScene) answered(t *testing.T) bool {
	t.Helper()
	return s.a.windowOf(t, s.a.master, concentrationSaveKind) == nil
}

// struckScene is a scene whose save a blow on Pensantus asks, answered by Ana with a 1 until the row says otherwise.
func struckScene(a *armed, e *playv1.Encounter) *answeredScene {
	s := &answeredScene{a: a, e: e}
	s.ask = func(t *testing.T) {
		t.Helper()
		a.blowOnPensantus(t, s.e, 6)
	}
	s.answer = func(t *testing.T) {
		t.Helper()
		s.send(t, a.ana, concentrationFace(1))
	}
	s.spent = s.answered
	return s
}

func webScene(t *testing.T) *answeredScene {
	t.Helper()
	a := newCasters(t)
	e := a.castersFightNPCFirst(t)
	a.concentrate(t, "Pensantus", webSpell)
	return struckScene(a, e)
}

// noHeldRolls takes out the rows of the answered held rolls, which stay after an undo as after any held roll's.
func noHeldRolls(diff []string) []string {
	return slices.DeleteFunc(slices.Clone(diff), func(l string) bool { return strings.Contains(l, "db/inspiration_holds[") })
}

// undoneSave asks, answers, and undoes twice: the question open again, then the fight as after the same ask undone
// with no answer.
func undoneSave(t *testing.T, build func(t *testing.T) *answeredScene) {
	t.Helper()
	s := build(t)
	w := newUndoWatch(t, s.a)
	before := w.picture(t)
	s.ask(t)
	open := w.picture(t)
	s.answer(t)
	if !s.spent(t) {
		t.Fatal("the answer ended or spent nothing")
	}
	saveLine := []playv1.CombatLogKind{playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION_WINDOW}
	if got := offeredLines(t, s.a, s.a.master, s.e); !slices.Equal(got, saveLine) {
		t.Errorf("lines offering the undo of the answer = %v, want the save's own", got)
	}
	s.a.undoLast(t, s.e)
	if s.spent(t) {
		t.Error("after the undo of the answer what it ended or spent is still gone")
	}
	if d := noHeldRolls(difference(open, w.picture(t))); len(d) != 0 {
		t.Errorf("after the undo of the answer, the difference from the open question = %q, want none", d)
	}
	s.a.undoLast(t, s.e)
	got := difference(before, w.picture(t))

	n := build(t)
	nw := newUndoWatch(t, n.a)
	unanswered := nw.picture(t)
	n.ask(t)
	n.a.undoLast(t, n.e)
	if want := difference(unanswered, nw.picture(t)); !slices.Equal(acrossFights(noHeldRolls(got)), acrossFights(want)) {
		t.Errorf("after the second undo, the difference from before the ask = %q, want %q", got, want)
	}
}

var undoneSaves = []struct {
	name  string
	build func(t *testing.T) *answeredScene
}{
	{"failed, with the spell's effects", func(t *testing.T) *answeredScene {
		t.Helper()
		a := newCasters(t)
		e := a.castersFightNPCFirst(t)
		a.mustAddEffect(t, e, blessKey, []string{"Toren"}, withCaster(t, a, "Pensantus"))
		s := struckScene(a, e)
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return a.concentrationAs(t, a.master, "Pensantus") == "" && cardOf(t, byLabel(t, a.get(t, a.master), "Toren"), blessKey) == nil
		}
		return s
	}},
	{"failed, with the spell's area", func(t *testing.T) *answeredScene {
		t.Helper()
		a := newCasters(t)
		e := a.passTo(t, a.castersFightNPCFirst(t), "Pensantus")
		a.mustCast(t, a.ana, e, "Pensantus", webSpell, slotOfLevel(2), nil, noCastRoll)
		s := struckScene(a, a.passTo(t, e, "Capitão Goblin"))
		if len(a.get(t, a.master).GetZones()) != 1 {
			t.Fatal("the web made no area")
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return len(a.get(t, a.master).GetZones()) == 0
		}
		return s
	}},
	{"failed, with Hunter's Mark", func(t *testing.T) *answeredScene {
		t.Helper()
		a := newCasters(t)
		e := a.castersFightNPCFirst(t)
		markWithHuntersMark(t, a, e, "Pensantus", "Toren")
		s := struckScene(a, e)
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return huntersMarkOn(t, a.get(t, a.master), "Toren") == nil
		}
		return s
	}},
	{"kept", func(t *testing.T) *answeredScene {
		t.Helper()
		s := webScene(t)
		s.answer = func(t *testing.T) {
			t.Helper()
			s.send(t, s.a.ana, concentrationFace(20))
		}
		return s
	}},
	{"Manter by the master", func(t *testing.T) *answeredScene {
		t.Helper()
		s := webScene(t)
		s.answer = func(t *testing.T) {
			t.Helper()
			s.send(t, s.a.master, keepConcentration)
		}
		return s
	}},
	{"asked by the master, answered by the player", func(t *testing.T) *answeredScene {
		t.Helper()
		s := webScene(t)
		s.ask = func(t *testing.T) {
			t.Helper()
			if _, err := s.a.askConcentration(t, s.a.master, s.e, "Pensantus", 10, newKey()); err != nil {
				t.Fatalf("AskConcentrationSave() error = %v", err)
			}
		}
		return s
	}},
	{"the Inspiration", func(t *testing.T) *answeredScene {
		t.Helper()
		s := webScene(t)
		f := favorFightOf(t, s.a, s.e)
		f.give(t, s.a.pens)
		s.a.execSQL(t, `UPDATE character_favor SET granted_by_user_id = NULL`) // the undo of a spent Inspiration names no giver
		s.answer = func(t *testing.T) {
			t.Helper()
			s.a.h.roller.queue(1, 2)
			s.send(t, s.a.ana, func(r *playv1.ResolveConcentrationSaveRequest) {
				r.Roll, r.SpendFavor = &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true}, true
			})
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return !f.favorHolds(t)
		}
		return s
	}},
	{"a Bardic Inspiration die", func(t *testing.T) *answeredScene {
		t.Helper()
		s := webScene(t)
		a := s.a
		a.giveCombatantDie(t, "Pensantus", s.e)
		if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET inspiration_from = $2 WHERE id = $1`, a.id(t, "Pensantus"), a.id(t, "Brisa")); err != nil {
			t.Fatalf("name who gave the die: %v", err)
		}
		s.answer = func(t *testing.T) {
			t.Helper()
			res := s.send(t, a.ana, concentrationFace(1))
			if _, err := a.answerOutside(t, a.ana, res.GetHeldRollOffer().GetHoldId(), true, false, 2); err != nil {
				t.Fatalf("AnswerOutsideInspiration() error = %v", err)
			}
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return byLabel(t, a.get(t, a.ana), "Pensantus").GetInspirationDie() == nil
		}
		return s
	}},
	{"a reroll rule's use", func(t *testing.T) *answeredScene {
		t.Helper()
		r := d20RerollParty(t, true, d20RerollEffects("2", 2, "1"), "", "Pensantus")
		e := r.castersFightNPCFirst(t)
		r.concentrate(t, "Pensantus", webSpell)
		s := struckScene(r.armed, e)
		s.answer = func(t *testing.T) {
			t.Helper()
			res := s.send(t, r.ana, concentrationFace(2))
			r.rolledAgain(t, r.ana, res.GetHeldRollOffer(), 3)
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return r.leftOf(t, r.pens, rerollUses) == 1
		}
		return s
	}},
	{"Indomitable", func(t *testing.T) *answeredScene {
		t.Helper()
		a := multiclassTable(t)
		e := a.castersFightNPCFirst(t)
		a.concentrate(t, "Pensantus", webSpell)
		s := struckScene(a, e)
		s.answer = func(t *testing.T) {
			t.Helper()
			res := s.send(t, a.ana, concentrationFace(5))
			a.h.roller.queue(17)
			if _, err := a.answerHeldRoll(t, a.ana, res.GetHeldRollOffer().GetHoldId(), indomitableAnswer(true, 0)); err != nil {
				t.Fatalf("AnswerHeldRoll() error = %v", err)
			}
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			used, _ := resourceUsed(a.vitals(t, a.pens), "indomitable")
			return used == 1
		}
		return s
	}},
	{"a maneuver's die", func(t *testing.T) *answeredScene {
		t.Helper()
		g := newRollDiceTable(t)
		e := g.castersFightNPCFirst(t)
		g.concentrate(t, "Pensantus", webSpell)
		s := struckScene(g.armed, e)
		s.answer = func(t *testing.T) {
			t.Helper()
			g.h.roller.queue(1, 2)
			s.send(t, g.ana, func(r *playv1.ResolveConcentrationSaveRequest) {
				r.Roll, r.ManeuverKey = &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true}, g.brace
			})
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return g.usesLeft(t) == 1
		}
		return s
	}},
	{"Legendary Resistance on an NPC", func(t *testing.T) *answeredScene {
		t.Helper()
		a, e := dragonDuel(t)
		s := &answeredScene{a: a, e: e}
		s.ask = func(t *testing.T) {
			t.Helper()
			a.bitesTheDragon(t, e)
		}
		s.answer = func(t *testing.T) {
			t.Helper()
			s.send(t, a.master, resistingConcentration(concentrationFace(1)))
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return a.resistanceSpent(t) == 1
		}
		return s
	}},
	{"a Resistance d4", func(t *testing.T) *answeredScene {
		t.Helper()
		s := webScene(t)
		a := s.a
		a.mustAddEffect(t, s.e, resistanceKey, []string{"Pensantus"}, withCaster(t, a, "Brisa"))
		s.answer = func(t *testing.T) {
			t.Helper()
			a.h.roller.queue(1, 4)
			s.send(t, a.ana, func(r *playv1.ResolveConcentrationSaveRequest) {
				r.Roll = &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true}
			})
		}
		s.spent = func(t *testing.T) bool {
			t.Helper()
			return cardOf(t, byLabel(t, a.get(t, a.master), "Pensantus"), resistanceKey) == nil && a.concentrationAs(t, a.master, "Brisa") == ""
		}
		return s
	}},
}

func TestAnAnsweredConcentrationSaveIsUndoneBeforeWhatAskedIt(t *testing.T) {
	t.Parallel()
	for _, tt := range undoneSaves {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			undoneSave(t, tt.build)
		})
	}
}

func TestAConcentrationSaveAnsweredAgainIsUndoneAgain(t *testing.T) {
	t.Parallel()
	s := webScene(t)
	w := newUndoWatch(t, s.a)
	s.ask(t)
	open := w.picture(t)
	s.answer(t)
	s.a.undoLast(t, s.e)
	s.send(t, s.a.ana, concentrationFace(20))
	if got := s.a.concentratingOn(t, "Pensantus"); got != webSpell {
		t.Errorf("after a 20 Pensantus concentrates on %q, want %q", got, webSpell)
	}
	s.a.undoLast(t, s.e)
	if d := difference(open, w.picture(t)); len(d) != 0 {
		t.Errorf("after the second answer's undo, the difference from the open question = %q, want none", d)
	}
}

// A save stored with no hit points kept is no action to undo: it closes the chain.
func TestAConcentrationSaveStoredWithNoHitPointsKeptClosesTheChain(t *testing.T) {
	t.Parallel()
	s := webScene(t)
	s.ask(t)
	s.answer(t)
	var id string
	err := s.a.h.pool.QueryRow(t.Context(),
		`UPDATE session_events SET payload = payload - 'hp_kept' - 'holds' WHERE kind = $1 RETURNING id`, eventConcentrationSaveRolled).Scan(&id)
	if err != nil {
		t.Fatalf("rewrite the stored save: %v", err)
	}
	if got := s.a.log(t, s.a.master, s.e).GetUndoableEventId(); got != "" {
		t.Errorf("the log offers the undo of %q, want none", got)
	}
	err = s.a.undo(t, s.a.master, s.e, id)
	wantBlockedBy(t, "the undo of an older save", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO)
}

func TestAConcentrationSaveIsNotUndoneAfterTheSaversVitalsWereAdjusted(t *testing.T) {
	t.Parallel()
	s := webScene(t)
	s.ask(t)
	s.answer(t)
	s.a.correct(t, s.a.pens, hpIs(5))
	err := s.a.undo(t, s.a.master, s.e, s.a.log(t, s.a.master, s.e).GetUndoableEventId())
	wantBlockedBy(t, "the undo after an Ajustar", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNDO_TARGET_CHANGED)
}

// heldForTheSave is a turn that waits for the Goblin's save against Hold Person, which Pensantus concentrates on.
func heldForTheSave(t *testing.T) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := newCasters(t)
	e := a.passTo(t, a.holdTheGoblin(t), "Goblin")
	if _, err := a.endTurnRaw(t, a.master, e, true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("no saving throw window holds the turn")
	}
	return a, e, w.GetId()
}

// wantTurnPassedAndNothingToUndo requires that the Goblin's turn is over and no undo is offered.
func wantTurnPassedAndNothingToUndo(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	if got := current(a.get(t, a.master)); got == "Goblin" || got == "" {
		t.Fatalf("current = %q, want the next one: the case is not the one under test", got)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("the log offers the undo of %q after the turn passed, want none", got)
	}
}

func TestASaveWhoseAnswerPassesTheTurnLeavesNothingToUndo(t *testing.T) {
	t.Parallel()
	a, e, goblins := heldForTheSave(t)
	if _, err := a.askConcentration(t, a.master, e, "Pensantus", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	a.skipSave(t, e, goblins)
	s := &answeredScene{a: a, e: e}
	s.send(t, a.ana, concentrationFace(20))
	wantTurnPassedAndNothingToUndo(t, a, e)
}

// The Goblin's turn waits for no one here by the row written by hand: the app opens a Rebuke's question by a damage, and
// none lands while a turn waits.
func TestAPassThatPassesTheTurnLeavesNothingToUndo(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, pactWarlock)
	passer, window := rebukeStrike(t, a, e, func() {})
	a.execSQL(t, `UPDATE combatants SET turn_state = 'ended' WHERE id = $1`, a.id(t, "Goblin"))
	a.mustAnswer(t, passer, e, window, passAnswer)
	wantTurnPassedAndNothingToUndo(t, a, e)
}
