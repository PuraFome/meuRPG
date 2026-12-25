package play

import (
	"slices"
	"testing"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/autopass"
)

// The clock of the automatic pass (RN-31): when a window's turn came (opened_at) and how long ago that is (open_ms), and
// the key of the pass, made of both the id and that moment.

const (
	oppKind = playv1.ReactionKind_REACTION_KIND_OPPORTUNITY
)

// startOf is the moment the service's clock is at, to compare a window's start with.
func (a *armed) nowIs(t *testing.T) time.Time {
	t.Helper()
	return a.h.clock.Now()
}

// wantStart checks the window u reads of the kind has a start at want (to the second) and an age on the clock.
func (a *armed) wantStart(t *testing.T, u *user, kind playv1.ReactionKind, want time.Time) *playv1.ReactionWindow {
	t.Helper()
	w := a.windowOf(t, u, kind)
	if w == nil {
		t.Fatalf("no %v window", kind)
	}
	got := w.GetOpenedAt()
	if got == nil || got.AsTime().Before(want.Add(-time.Second)) || got.AsTime().After(want.Add(time.Second)) {
		t.Errorf("%v opened_at = %v, want about %v", kind, got.AsTime(), want)
	}
	if age := a.h.clock.Now().Sub(want).Milliseconds(); w.GetOpenMs() < age-1000 || w.GetOpenMs() > age+1000 {
		t.Errorf("%v open_ms = %d, want about %d", kind, w.GetOpenMs(), age)
	}
	return w
}

// wantNoStart checks the window u reads of the kind has no start.
func (a *armed) wantNoStart(t *testing.T, u *user, kind playv1.ReactionKind) {
	t.Helper()
	w := a.windowOf(t, u, kind)
	if w == nil {
		t.Fatalf("no %v window", kind)
	}
	if w.GetOpenedAt() != nil || w.GetOpenMs() != 0 {
		t.Errorf("%v: opened_at = %v, open_ms = %d, want none", kind, w.GetOpenedAt(), w.GetOpenMs())
	}
}

// The monk is asked first and the wizard waits: the wizard's start is when the monk's answer closed; the undo of that answer
// gives the monk a new start, a die marked before it keeps its own beginning, and the wizard has none again.
func TestAWindowsStartFollowsTheTurnToAnswerIt(t *testing.T) {
	t.Parallel()
	r, e := slowFallRig(t, 4, "6d6", true, fiveSixTimes()...)
	r.torenFalls(t)
	opened := r.nowIs(t)
	for _, u := range []*user{r.caio, r.master} {
		r.wantStart(t, u, slowFallKind, opened)
	}
	for _, u := range []*user{r.ana, r.master} {
		r.wantNoStart(t, u, featherKind)
	}
	if w := r.windowOf(t, r.caio, featherKind); w != nil {
		t.Errorf("Toren's player reads the wizard's window: %v", w)
	}
	if w := r.windowOf(t, r.bia, slowFallKind); w != nil {
		t.Errorf("another player reads the monk's window: %v", w)
	}
	monk := r.windowOf(t, r.caio, slowFallKind)
	if err := r.markRolling(t, r.caio, e, monk.GetId()); err != nil {
		t.Fatalf("MarkReactionRolling() error = %v", err)
	}
	began := r.windowOf(t, r.caio, slowFallKind).GetWaitBeganAt().AsTime()
	r.h.clock.advance(20 * time.Second)
	r.mustAnswer(t, r.caio, e, monk.GetId(), use)
	answeredAt := r.nowIs(t)
	for _, u := range []*user{r.ana, r.master} {
		r.wantStart(t, u, featherKind, answeredAt)
	}
	r.h.clock.advance(20 * time.Second)
	r.undoLast(t)
	undone := r.nowIs(t)
	again := r.wantStart(t, r.caio, slowFallKind, undone)
	if got := again.GetWaitBeganAt().AsTime(); !got.Equal(began) || again.GetWaitedMs() < 40_000 {
		t.Errorf("the die marked before: wait_began_at = %v (%d ms), want %v kept", got, again.GetWaitedMs(), began)
	}
	r.wantNoStart(t, r.ana, featherKind)
}

// The master's clock passes a window with the key of its start; the undo gives a new start and the pass of it, with its own
// key, closes the window again and is recorded as alone. The old key is not the new pass.
func TestTheAutomaticPassOfAWindowTakenBackIsANewPass(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.readyThenPass(t, nil)
	w := a.mustFire(t, e, "Toren")
	pass := func() string {
		seen := a.windowOf(t, a.master, kindReadied)
		key := autopass.Key(seen.GetId(), seen.GetOpenedAt().AsTime())
		a.h.clock.advance(31 * time.Second)
		a.mustAnswer(t, a.master, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
			passAnswer(r)
			r.IdempotencyKey = key
		})
		return key
	}
	alone := func() {
		t.Helper()
		var n int
		if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM reaction_windows WHERE id = $1 AND status = 'answered' AND outcome->>'alone' = 'true'`, w.GetId()).Scan(&n); err != nil || n != 1 {
			t.Errorf("the window passed alone: rows %d, err %v", n, err)
		}
	}
	first := pass()
	alone()
	a.undoLast(t, a.get(t, a.master))
	if second := pass(); second == first {
		t.Errorf("the second pass has the first one's key %s", first)
	}
	if a.windowOf(t, a.master, kindReadied) != nil {
		t.Error("the second pass left the window open")
	}
	alone()
}

// An NPC's window, a concentration save and a readied window held for other reactions never pass by themselves.
func TestAWindowThatNeverPassesHasNoStart(t *testing.T) {
	t.Parallel()
	t.Run("an NPC's", func(t *testing.T) {
		t.Parallel()
		a, e := mageFight(t)
		if _, err := a.attackAs(t, a.caio, e, "Toren", battleaxe, "Mago", d20(15), false); err != nil {
			t.Fatalf("RollAttack() error = %v", err)
		}
		a.wantNoStart(t, a.master, playv1.ReactionKind_REACTION_KIND_SHIELD)
	})
	t.Run("a concentration save", func(t *testing.T) {
		t.Parallel()
		a, _ := concentratingHit(t, 4)
		for _, u := range []*user{a.master, a.ana} {
			a.wantNoStart(t, u, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
		}
	})
}

// A readied attack held for another reaction has no start; when the held attack is dropped the window is asked again, and the
// wait starts then, not when the window was opened.
func TestADroppedReadiedAttackStartsItsWaitAgain(t *testing.T) {
	t.Parallel()
	a, e := protectionFight(t, protector())
	e, w, pre := heldReadiedAttack(t, a, e, playv1.ReactionKind_REACTION_KIND_PROTECTION)
	a.wantNoStart(t, a.master, kindReadied)
	a.h.clock.advance(time.Minute)
	a.execSQL(t, `UPDATE combatants SET defeated = true WHERE label = 'Toren'`)
	a.mustAnswer(t, a.ana, e, pre.GetId(), passAnswer)
	// The goblin is the master's, so its window has no start for him: the row says when the wait began again.
	var waited float64
	if err := a.h.pool.QueryRow(t.Context(), `SELECT EXTRACT(EPOCH FROM ($2::timestamptz - created_at))::float8 FROM reaction_windows WHERE id = $1`, w.GetId(), a.nowIs(t)).Scan(&waited); err != nil || waited > 10 {
		t.Errorf("the dropped action's window has waited %v s (err %v), want its wait to start at the drop", waited, err)
	}
}

// An offer's start is when it was made; put back by an undo, when it was put back, and the offers keep their order.
func TestAnOffersStartIsNewWhenItIsPutBack(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.moveOffering(t, "Goblin 1", 6, 8) // out of turn: a placement beside Toren and Pensantus
	c.onTurnOf(t, c.get(t, c.master), "Goblin 1")
	c.moveOffering(t, "Goblin 1", 9, 8)
	made := c.nowIs(t)
	ids := func() (out []string) {
		for _, o := range c.offersOf(t, c.master) {
			out = append(out, o.GetId())
		}
		return out
	}
	before := ids()
	if len(before) < 2 {
		t.Fatalf("offers = %v, want two or more", before)
	}
	reactor := c.offersOf(t, c.master)[0].GetReactorId()
	owner := map[string]*user{c.id(t, "Toren"): c.caio, c.id(t, "Pensantus"): c.ana, c.id(t, "Brisa"): c.bia}[reactor]
	c.wantStart(t, owner, oppKind, made)
	c.wantStart(t, c.master, oppKind, made)
	c.h.clock.advance(20 * time.Second)
	if err := c.decline(t, owner, before[0]); err != nil {
		t.Fatalf("DeclineOpportunity() error = %v", err)
	}
	c.h.clock.advance(20 * time.Second)
	c.undoLast(t)
	if got := ids(); !slices.Equal(got, before) {
		t.Errorf("offers after the undo = %v, want %v", got, before)
	}
	c.wantStart(t, owner, oppKind, c.nowIs(t))
}
