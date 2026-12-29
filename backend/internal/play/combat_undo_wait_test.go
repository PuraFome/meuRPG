package play

import (
	"slices"
	"testing"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The wait of a question the undo asks again starts at the undo (RN-31): with its old start the server would pass it before
// anybody read it. These tests need the database.

const rebukeKind = playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE

// askedQuestion is a question that waits in a fight, and what closes it.
type askedQuestion struct {
	a     *armed
	e     *playv1.Encounter
	kind  playv1.ReactionKind
	close func()
}

// answeredBy is the question of a pass case, closed by the answer of who answers it.
func answeredBy(tt passCase, kind playv1.ReactionKind, answer func(*playv1.AnswerReactionRequest)) func(*testing.T) askedQuestion {
	return func(t *testing.T) askedQuestion {
		t.Helper()
		a, e := tt.fight(t)
		who, window := tt.strike(t, a, e, func() {})
		return askedQuestion{a, e, kind, func() { a.mustAnswer(t, who, e, window, answer) }}
	}
}

var (
	shieldCase = passCase{fight: casterFight, strike: shieldStrike(false)}
	rebukeCase = passCase{strike: rebukeStrike, fight: func(t *testing.T) (*armed, *playv1.Encounter) {
		t.Helper()
		return reactorFight(t, pactWarlock)
	}}
)

func readiedClosedBy(answer func(*playv1.AnswerReactionRequest)) func(*testing.T) askedQuestion {
	return func(t *testing.T) askedQuestion {
		t.Helper()
		a := newArmed(t)
		e := a.readyThenPass(t, nil)
		w := a.mustFire(t, e, "Toren")
		return askedQuestion{a, e, kindReadied, func() { a.mustAnswer(t, a.caio, e, w.GetId(), answer) }}
	}
}

func featureClosedBy(answer func(*playv1.AnswerReactionRequest)) func(*testing.T) askedQuestion {
	return func(t *testing.T) askedQuestion {
		t.Helper()
		m := haloTable(t)
		e, w := m.haloWindow(t)
		return askedQuestion{m.armed, e, kindFeature, func() { m.mustAnswer(t, m.ana, e, w.GetId(), answer) }}
	}
}

func TestAQuestionTheUndoAsksAgainWaitsFromTheUndo(t *testing.T) {
	t.Parallel()
	for name, ask := range map[string]func(*testing.T) askedQuestion{
		"a Shield let pass":         answeredBy(shieldCase, shieldKind, passAnswer),
		"a Shield used":             answeredBy(shieldCase, shieldKind, useAnswer(1)),
		"a Hellish Rebuke let pass": answeredBy(rebukeCase, rebukeKind, passAnswer),
		"a Hellish Rebuke cast":     answeredBy(rebukeCase, rebukeKind, useWith(pactPayment)),
		"a readied attack let pass": readiedClosedBy(passAnswer),
		"a readied attack made":     readiedClosedBy(useTyped(15)),
		"a feature let pass":        featureClosedBy(passAnswer),
		"a feature used":            featureClosedBy(useAnswer(0)),
		"a Shield whose hit the master discards": func(t *testing.T) askedQuestion {
			t.Helper()
			a, e := casterFight(t)
			hit := a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Pensantus", d20(9)).GetPendingDamage().GetId()
			return askedQuestion{a, e, shieldKind, func() {
				if _, err := a.settle(t, a.master, e, hit, false); err != nil {
					t.Fatalf("DiscardPendingDamage() error = %v", err)
				}
			}}
		},
		"an opportunity attack made": func(t *testing.T) askedQuestion {
			t.Helper()
			a := newArmed(t)
			e := a.passTo(t, a.threeAndAGoblin(t), "Goblin")
			offer := a.mustOffer(t, e, "Goblin", "Toren").GetOpportunityOfferId()
			return askedQuestion{a, e, oppKind, func() {
				if _, err := a.attackAs(t, a.caio, e, "Toren", battleaxe, "Goblin", func(r *playv1.RollAttackRequest) {
					d20(2)(r)
					r.OpportunityOfferId = offer
				}, true); err != nil {
					t.Fatalf("RollAttack(on the offer) error = %v", err)
				}
			}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			q := ask(t)
			q.a.wantStart(t, q.a.master, q.kind, q.a.nowIs(t))
			q.a.h.clock.advance(20 * time.Second)
			q.close()
			if w := q.a.windowOf(t, q.a.master, q.kind); w != nil && w.GetOpenedAt() != nil {
				t.Fatalf("the question still waits: %v", w)
			}
			q.a.h.clock.advance(time.Minute)
			q.a.undoLast(t, q.a.get(t, q.a.master))
			q.a.wantStart(t, q.a.master, q.kind, q.a.nowIs(t))
		})
	}
}

// The server's own "Deixar passar" is undone as the master's: the first undo asks the question again, the server waits a
// whole time before it passes it again, and the undo after that one takes back what asked it.
func TestThePassOfTheServerIsUndoneAsTheMasters(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]passCase{"Shield": shieldCase, "Hellish Rebuke": rebukeCase} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := tt.fight(t)
			w := newUndoWatch(t, a)
			var before []string
			tt.strike(t, a, e, func() { before = w.picture(t) })
			asked := w.picture(t)
			clock := passing(a.h)
			stream := a.joined(t, a.bia)
			for range 2 {
				a.passesAt32(t, stream, clock, clock.next(t, 32*time.Second))
				for a.unpassed(t) > 0 { // the stream may still have told only the undo before the pass
					sawChange(t, stream)
				}
				a.undoLast(t, e)
				if d := difference(asked, w.picture(t)); len(d) != 0 {
					t.Errorf("after the undo of the server's pass, the difference from the open question = %q, want none", d)
				}
			}
			a.undoLast(t, e)
			if got, want := unnumbered(difference(before, w.picture(t))), unnumbered(undoneWithNoPass(t, tt)); !slices.Equal(got, want) {
				t.Errorf("after the last undo, the difference from before the action = %q, want %q", got, want)
			}
		})
	}
}
