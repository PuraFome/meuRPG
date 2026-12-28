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
	// runs counts the goroutines the clock started; done delivers when one of them ends.
	runs atomic.Int32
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
	h.spawn = func(f func()) {
		h.runs.Add(1)
		go func() {
			f()
			h.done <- struct{}{}
		}()
	}
	return h
}

// look takes the next look, which must be of s and be first or not.
func (h *hand) look(t *testing.T, s Session, first bool) lookCall {
	t.Helper()
	c := <-h.looks
	if c.s != s || c.first != first {
		t.Fatalf("look of %v first=%v, want %v first=%v", c.s, c.first, s, first)
	}
	return c
}

// finish ends the look, waits for its run to end and gives the timer it armed, nil for none.
func (h *hand) finish(c lookCall, r Look) *handTimer {
	c.end <- r
	<-h.done
	select {
	case tm := <-h.timers:
		return tm
	default:
		return nil
	}
}

// started fails unless the clock started n runs so far. A run starts on the caller's goroutine, so no wait is needed.
func (h *hand) started(t *testing.T, n int32) {
	t.Helper()
	if got := h.runs.Load(); got != n {
		t.Fatalf("runs started = %d, want %d", got, n)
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
	h.Join(table, 5)
	tm := h.finish(h.look(t, table, true), in(7*time.Second))
	checkTimer(t, tm, 7*time.Second)
	h.Join(table, 5) // a later page with the same number
	h.Join(table, 0) // and one that did not read it
	h.started(t, 1)
	h.Join(table, 6)
	if armed := h.finish(h.look(t, table, false), quiet); armed != nil || !tm.stopped.Load() {
		t.Errorf("a look with nothing to wait for armed %+v and left the old timer running", armed)
	}
	h.Join(other, 5) // another session has its own first page
	checkTimer(t, h.finish(h.look(t, other, true), in(time.Second)), time.Second)
}

func TestClockSeenLooksOnlyAtANewNumber(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Seen(table.ID, 1) // no page yet
	h.started(t, 0)
	h.Join(table, 5)
	h.finish(h.look(t, table, true), quiet)
	h.Seen(table.ID, 5)
	h.Seen(table.ID, 0)
	h.Seen(other.ID, 9)
	h.started(t, 1)
	h.Seen(table.ID, 6)
	h.finish(h.look(t, table, false), quiet)
	h.Seen(table.ID, 6)
	h.started(t, 2)
}

func TestClockWake(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Wake(table.ID) // no page yet
	h.started(t, 0)
	h.Join(table, 1)
	old := h.finish(h.look(t, table, true), in(time.Minute))
	h.Wake(table.ID)
	checkTimer(t, h.finish(h.look(t, table, false), in(time.Second)), time.Second)
	if !old.stopped.Load() {
		t.Error("the new arming left the old timer running")
	}
	old.f() // a stale timer that fires anyway only looks again
	h.finish(h.look(t, table, false), quiet)
}

func TestClockLooksOnceMoreAfterWakesDuringALook(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	c := h.look(t, table, true)
	h.Wake(table.ID)
	h.Seen(table.ID, 2)
	h.Join(table, 3)
	h.started(t, 1) // no look beside the one in progress
	c.end <- in(time.Minute)
	if tm := h.finish(h.look(t, table, false), in(time.Second)); tm == nil || tm.d != time.Second || len(h.timers) != 0 {
		t.Errorf("only the last look arms: got %+v and %d more", tm, len(h.timers))
	}
	h.started(t, 1)
}

func TestClockLooksAgainThroughTheTimerWhenDue(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	for _, next := range []time.Duration{0, -time.Second} {
		tm := h.finish(h.look(t, table, h.runs.Load() == 1), in(next))
		checkTimer(t, tm, next)
		tm.f()
	}
	h.finish(h.look(t, table, false), quiet)
}

// The retry grows while the looks fail, and first is asked until a look says it began.
func TestClockRetriesAFailedLookLaterAndLater(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	tm := h.finish(h.look(t, table, true), failed)
	for _, d := range []time.Duration{10, 20, 40, 60, 60} {
		tm.f()
		tm = h.finish(h.look(t, table, true), failed)
		checkTimer(t, tm, d*time.Second)
	}
	h.Wake(table.ID) // looks at once, and moves the retry on
	checkTimer(t, h.finish(h.look(t, table, true), Look{Failed: true, Begun: true}), time.Minute)
	h.Wake(table.ID)
	h.finish(h.look(t, table, false), quiet)
	h.Wake(table.ID)
	checkTimer(t, h.finish(h.look(t, table, false), failed), 5*time.Second)
	h.Seen(table.ID, 2)
	checkTimer(t, h.finish(h.look(t, table, false), failed), 10*time.Second)
}

// A failed look that still has a wait is armed for the sooner of the two.
func TestClockArmsTheSoonerOfTheRetryAndTheWait(t *testing.T) {
	t.Parallel()
	h := newHand()
	h.Join(table, 1)
	part := func(next time.Duration) Look { return Look{Next: next, Armed: true, Failed: true, Begun: true} }
	checkTimer(t, h.finish(h.look(t, table, true), part(time.Second)), time.Second)
	h.Wake(table.ID)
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
	<-h.done
	tm := <-h.timers
	checkTimer(t, tm, 5*time.Second)
	tm.f()
	<-h.done
	checkTimer(t, <-h.timers, 10*time.Second)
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
	tm.f()
	h.Wake(table.ID)
	h.Seen(table.ID, 2)
	h.started(t, 1)
	h.Join(table, 1)
	h.finish(h.look(t, table, true), quiet)
}

func TestClockArmsNothingWhenTheLastPageLeftDuringALook(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]Look{"armed": in(time.Minute), "failed": failed} {
		h := newHand()
		leave := h.Join(table, 1)
		c := h.look(t, table, true)
		h.Wake(table.ID)
		leave()
		h.Wake(table.ID)
		if tm := h.finish(c, r); tm != nil {
			t.Errorf("%s: armed %+v with no page", name, tm)
		}
		h.Join(table, 1)
		h.finish(h.look(t, table, true), quiet)
	}
}

func TestClockGivesAPageThatJoinsDuringALookItsOwnFirstLook(t *testing.T) {
	t.Parallel()
	h := newHand()
	leave := h.Join(table, 1)
	c := h.look(t, table, true)
	leave()
	h.Join(table, 1)
	h.started(t, 1) // the new first look waits for the old one
	c.end <- in(time.Minute)
	checkTimer(t, h.finish(h.look(t, table, true), in(time.Second)), time.Second)
}

func TestClockClose(t *testing.T) {
	t.Parallel()
	h := newHand()
	leave := h.Join(table, 1)
	tm := h.finish(h.look(t, table, true), in(time.Minute))
	h.Join(other, 1)
	c := h.look(t, other, true)
	h.Wake(other.ID)
	h.Close()
	h.Close()
	if !tm.stopped.Load() {
		t.Error("Close left a timer running")
	}
	if armed := h.finish(c, in(time.Minute)); armed != nil {
		t.Errorf("a look that ended after Close armed %+v", armed)
	}
	tm.f()
	h.Wake(table.ID)
	h.Seen(table.ID, 2)
	h.Join(Session{ID: "s3"}, 1)()
	leave()
	h.started(t, 2)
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
