package autopass

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

var (
	table = Session{ID: "s1", CampaignID: "c1"}
	other = Session{ID: "s2", CampaignID: "c1"}
)

// lookCall is a look in progress: it ends when the test sends its result.
type lookCall struct {
	s     Session
	first bool
	end   chan Look
}

type handTimer struct {
	d       time.Duration
	f       func()
	stopped atomic.Bool
}

// hand is a Clock moved by the test: its timers are fired and its looks ended by hand.
type hand struct {
	*Clock
	looks  chan lookCall
	timers chan *handTimer
	// done delivers when a fired kick returns.
	done chan struct{}
}

func newHand() *hand {
	h := &hand{looks: make(chan lookCall), timers: make(chan *handTimer, 16), done: make(chan struct{}, 16)}
	h.Clock = NewClock(
		func(d time.Duration, f func()) func() {
			tm := &handTimer{d: d, f: f}
			h.timers <- tm
			return func() { tm.stopped.Store(true) }
		},
		func(s Session, first bool) Look {
			c := lookCall{s: s, first: first, end: make(chan Look)}
			h.looks <- c
			return <-c.end
		})
	return h
}

// queued takes the next timer armed and not stopped, nil for none. A timer is armed before the call that asks for it returns,
// so no wait is needed to find it.
func (h *hand) queued() *handTimer {
	for {
		select {
		case tm := <-h.timers:
			if !tm.stopped.Load() {
				return tm
			}
		default:
			return nil
		}
	}
}

// fire runs a timer on a goroutine of its own, as time.AfterFunc does.
func (h *hand) fire(tm *handTimer) {
	go func() {
		tm.f()
		h.done <- struct{}{}
	}()
}

// take takes the next look of a timer already fired, which must be of s and be first or not.
func (h *hand) take(t *testing.T, s Session, first bool) lookCall {
	t.Helper()
	c := <-h.looks
	if c.s != s || c.first != first {
		t.Fatalf("look of %v first=%v, want %v first=%v", c.s, c.first, s, first)
	}
	return c
}

// look fires the immediate look the clock has queued and takes it.
func (h *hand) look(t *testing.T, s Session, first bool) lookCall {
	t.Helper()
	tm := h.queued()
	checkTimer(t, tm, 0)
	h.fire(tm)
	return h.take(t, s, first)
}

// finish ends the look, waits for its timer to return and gives the one it armed, nil for none.
func (h *hand) finish(c lookCall, r Look) *handTimer {
	c.end <- r
	<-h.done
	return h.queued()
}

// idle fails if the clock has a timer to fire.
func (h *hand) idle(t *testing.T) {
	t.Helper()
	if tm := h.queued(); tm != nil {
		t.Fatalf("a timer of %v is armed, want none", tm.d)
	}
}

// quiet is a look that did its part and has nothing to wait for; failed, one that could not begin.
var quiet, failed = Look{Begun: true}, Look{Failed: true}

func in(d time.Duration) Look { return Look{Next: d, Armed: true, Begun: true} }

func checkTimer(t *testing.T, tm *handTimer, d time.Duration) {
	t.Helper()
	if tm == nil || tm.d != d || tm.stopped.Load() {
		t.Fatalf("timer = %+v, want one of %v running", tm, d)
	}
}

func TestClockLooksWhenTheFirstPageConnects(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 0) // 0 is a number like any other
	tm := h.finish(h.look(t, table, true), in(7*time.Second))
	checkTimer(t, tm, 7*time.Second)
	h.Join(table, 0) // a later page with the same number
	h.idle(t)
	h.Join(table, 6)
	if armed := h.finish(h.look(t, table, false), quiet); armed != nil || !tm.stopped.Load() {
		t.Errorf("a look with nothing to wait for armed %+v and left the old timer running", armed)
	}
	h.Join(other, 0) // another session has its own first page
	checkTimer(t, h.finish(h.look(t, other, true), in(time.Second)), time.Second)
}

func TestClockSeenLooksOnlyAtANewNumber(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Seen(table.ID, 1) // no page yet
	h.idle(t)
	h.Join(table, 5)
	h.finish(h.look(t, table, true), quiet)
	h.Seen(table.ID, 5)
	h.Seen(other.ID, 9)
	h.idle(t)
	h.Seen(table.ID, 6)
	h.finish(h.look(t, table, false), quiet)
	h.Seen(table.ID, 6)
	h.idle(t)
}

func TestClockLooksAgainWhenTheWaitEnds(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	tm := h.finish(h.look(t, table, true), in(time.Minute))
	h.fire(tm)
	tm = h.finish(h.take(t, table, false), in(0)) // already due: through the timer again
	checkTimer(t, tm, 0)
	h.fire(tm)
	checkTimer(t, h.finish(h.take(t, table, false), in(-time.Second)), -time.Second)
	h.fire(tm) // a stale timer that fires anyway only looks again
	h.finish(h.take(t, table, false), quiet)
}

func TestClockLooksOneAtATimeAndLosesNoNumber(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	c := h.look(t, table, true)
	if h.sessions[table.ID].looking.TryLock() {
		t.Fatal("the look does not hold the session")
	}
	h.Seen(table.ID, 2)
	h.Seen(table.ID, 3)
	tm := h.queued()
	checkTimer(t, tm, 0)
	h.idle(t) // one look for both numbers
	h.fire(tm)
	c.end <- in(time.Minute) // the look that was overtaken arms nothing
	<-h.done
	c = h.take(t, table, false)
	h.idle(t)
	checkTimer(t, h.finish(c, in(time.Second)), time.Second)
}

// A look that a new number overtook leaves the immediate look in place.
func TestClockKeepsTheLookAskedDuringALook(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	c := h.look(t, table, true)
	h.Seen(table.ID, 2)
	checkTimer(t, h.finish(c, in(time.Minute)), 0)
}

// The retry grows while the looks fail, and first is asked until a look says it began.
func TestClockRetriesAFailedLookLaterAndLater(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	tm := h.finish(h.look(t, table, true), failed)
	checkTimer(t, tm, 5*time.Second)
	for _, d := range []time.Duration{10, 20, 40, 60, 60} {
		h.fire(tm)
		tm = h.finish(h.take(t, table, true), failed)
		checkTimer(t, tm, d*time.Second)
	}
	h.Seen(table.ID, 2) // looks at once, and moves the retry on
	checkTimer(t, h.finish(h.look(t, table, true), Look{Failed: true, Begun: true}), time.Minute)
	h.Seen(table.ID, 3)
	h.finish(h.look(t, table, false), quiet)
	h.Seen(table.ID, 4)
	checkTimer(t, h.finish(h.look(t, table, false), failed), 5*time.Second)
}

// A failed look that still has a wait is armed for the sooner of the two.
func TestClockArmsTheSoonerOfTheRetryAndTheWait(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	part := func(next time.Duration) Look { return Look{Next: next, Armed: true, Failed: true, Begun: true} }
	checkTimer(t, h.finish(h.look(t, table, true), part(time.Second)), time.Second)
	h.Seen(table.ID, 2)
	checkTimer(t, h.finish(h.look(t, table, false), part(time.Minute)), 10*time.Second)
}

func TestClockRetriesALookThatPanics(t *testing.T) {
	t.Parallel()
	h := newHand()
	var firsts []bool
	h.Clock.look = func(_ Session, first bool) Look {
		firsts = append(firsts, first)
		panic("a bad row")
	}
	h.Join(table, 1)
	for _, d := range []time.Duration{5, 10} {
		h.queued().f() // the panic does not block, so the timer runs here
		tm := h.queued()
		checkTimer(t, tm, d*time.Second)
		h.timers <- tm
	}
	if !slices.Equal(firsts, []bool{true, true}) {
		t.Errorf("first of the looks = %v, want true twice", firsts)
	}
}

func TestClockForgetsTheSessionWithItsLastPage(t *testing.T) {
	t.Parallel()
	h := newHand()
	one := h.Join(table, 1)
	two := h.Join(table, 1)
	tm := h.finish(h.look(t, table, true), in(time.Minute))
	one()
	one() // leaving twice is leaving once
	if tm.stopped.Load() {
		t.Fatal("the timer stopped while a page is connected")
	}
	two()
	if !tm.stopped.Load() {
		t.Error("the timer runs with no page")
	}
	tm.f() // no look: it would block here
	h.Seen(table.ID, 2)
	h.idle(t)
	h.Join(table, 1)
	h.finish(h.look(t, table, true), quiet)
}

func TestClockRunsNoLookForASessionAlreadyLeft(t *testing.T) {
	t.Parallel()
	h := newHand()
	leave := h.Join(table, 1)
	tm := h.queued()
	leave()
	tm.f() // a look would block here
	h.idle(t)
}

func TestClockArmsNothingWhenTheLastPageLeftDuringALook(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]Look{"armed": in(time.Minute), "failed": failed} {
		h := newHand()
		leave := h.Join(table, 1)
		c := h.look(t, table, true)
		leave()
		if tm := h.finish(c, r); tm != nil {
			t.Errorf("%s: armed %+v with no page", name, tm)
		}
	}
}

// A page that comes back gets its own first look, without waiting for the one it left behind.
func TestClockIsFirstAgainForAPageThatComesBack(t *testing.T) {
	t.Parallel()
	h := newHand()
	leave := h.Join(table, 1)
	old := h.look(t, table, true)
	leave()
	h.Join(table, 1)
	back := h.look(t, table, true)
	if tm := h.finish(old, in(time.Minute)); tm != nil {
		t.Errorf("the look left behind armed %+v", tm)
	}
	checkTimer(t, h.finish(back, in(time.Second)), time.Second)
}

func TestClockClose(t *testing.T) {
	t.Parallel()
	h := newHand()
	leave := h.Join(table, 1)
	tm := h.finish(h.look(t, table, true), in(time.Minute))
	h.Join(other, 1)
	c := h.look(t, other, true)
	h.Close()
	h.Close()
	if !tm.stopped.Load() {
		t.Error("Close left a timer running")
	}
	if armed := h.finish(c, in(time.Minute)); armed != nil {
		t.Errorf("a look that ended after Close armed %+v", armed)
	}
	h.Seen(table.ID, 2)
	h.Join(Session{ID: "s3"}, 1)()
	leave()
	h.idle(t)
}

// A timer function that never runs what it is given switches the clock off.
func TestClockLooksOnlyThroughItsTimer(t *testing.T) {
	t.Parallel()
	var armed atomic.Int32
	c := NewClock(
		func(time.Duration, func()) func() {
			armed.Add(1)
			return func() {}
		},
		func(Session, bool) Look {
			t.Error("looked without the timer")
			return quiet
		})
	c.Join(table, 1)
	c.Seen(table.ID, 2)
	if armed.Load() != 2 {
		t.Errorf("timers armed = %d, want 2", armed.Load())
	}
}

// With no timer function the clock uses time.AfterFunc.
func TestClockDefaultTimer(t *testing.T) {
	t.Parallel()
	looks := make(chan bool)
	c := NewClock(nil, func(_ Session, first bool) Look {
		looks <- first
		return Look{Armed: first, Begun: true}
	})
	t.Cleanup(c.Close)
	c.Join(table, 1)
	if first, again := <-looks, <-looks; !first || again {
		t.Errorf("looks were first=%v then first=%v, want true then false", first, again)
	}
}
