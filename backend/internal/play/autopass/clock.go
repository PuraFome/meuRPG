package autopass

import (
	"sync"
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/platform/safego"
)

// Session is a game session whose waits a Clock watches.
type Session struct{ ID, CampaignID string }

// Look is what a look found. The service logs its errors.
type Look struct {
	// Next is in how long the soonest wait is due, when Armed.
	Next  time.Duration
	Armed bool
	// Failed: something must be tried again. Begun: a first look did its part, so first is not asked again.
	Failed, Begun bool
}

// Clock keeps one timer per game session with a connected page, for its soonest wait. The looks of a session never overlap.
type Clock struct {
	after func(d time.Duration, f func()) (stop func())
	look  func(s Session, first bool) Look
	spawn func(f func())

	mu       sync.Mutex
	sessions map[string]*watch
	closed   bool
}

// watch is one session of a Clock. It stays in the map while it has a page or a look in progress.
type watch struct {
	s     Session
	pages int
	seq   int64
	// failures counts the failed looks in a row.
	failures int
	// first: no look has begun since the first page connected. again: a wake came during the look.
	first, running, again bool
	stop                  func() // the armed timer's, or a no-op
}

// NewClock makes a Clock. look reads a session's waits. after runs f once, d from now, never on the caller's goroutine
// (nil means time.AfterFunc).
func NewClock(after func(time.Duration, func()) func(), look func(Session, bool) Look) *Clock {
	if after == nil {
		after = func(d time.Duration, f func()) func() {
			t := time.AfterFunc(d, f)
			return func() { t.Stop() }
		}
	}
	return &Clock{after: after, look: look, spawn: func(f func()) { safego.Go(nil, "the look of a reaction clock", f) }, sessions: map[string]*watch{}}
}

// Join records a page of the session that connected having read seq. The page's leave is safe to call more than once.
func (c *Clock) Join(s Session, seq int64) (leave func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return func() {}
	}
	w := c.sessions[s.ID]
	if w == nil {
		w = &watch{s: s, stop: func() {}}
		c.sessions[s.ID] = w
	}
	w.pages++
	if w.pages == 1 {
		w.seq, w.first, w.failures = seq, true, 0
		c.kick(w)
	} else {
		c.seen(w, seq)
	}
	return sync.OnceFunc(func() { c.leave(w) })
}

// Seen takes the number that a heartbeat or a committed write of the session read, and looks again if it is a new one.
// A seq of 0 was not read.
func (c *Clock) Seen(sessionID string, seq int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w := c.watched(sessionID); w != nil {
		c.seen(w, seq)
	}
}

// Wake looks at the session's waits now.
func (c *Clock) Wake(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w := c.watched(sessionID); w != nil {
		c.kick(w)
	}
}

// Close stops every timer. The clock does nothing after it.
func (c *Clock) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for _, w := range c.sessions {
		w.stop()
	}
}

// watched is the session if it has a page and the clock is open. The mutex is held, as in seen, kick and arm.
func (c *Clock) watched(sessionID string) *watch {
	if w := c.sessions[sessionID]; w != nil && w.pages > 0 && !c.closed {
		return w
	}
	return nil
}

func (c *Clock) seen(w *watch, seq int64) {
	if seq != 0 && seq != w.seq {
		w.seq = seq
		c.kick(w)
	}
}

// kick starts a look, or asks the one in progress for another after it.
func (c *Clock) kick(w *watch) {
	if w.running {
		w.again = true
		return
	}
	w.running = true
	c.spawn(func() { c.run(w) })
}

func (c *Clock) run(w *watch) {
	c.mu.Lock()
	for !c.closed && w.pages > 0 {
		first := w.first
		w.first, w.again = false, false
		c.mu.Unlock()
		l := c.try(w.s, first)
		c.mu.Lock()
		w.first = w.first || first && !l.Begun
		l = w.retried(l)
		if !w.again {
			c.arm(w, l)
			break
		}
	}
	w.running = false
	if w.pages == 0 {
		delete(c.sessions, w.s.ID)
	}
	c.mu.Unlock()
}

// try is a look whose panic is a failure, so that the session is retried and not left running for ever.
func (c *Clock) try(s Session, first bool) (l Look) {
	defer safego.Recover(nil, "the look of a reaction clock", func() { l = Look{Failed: true} })
	return c.look(s, first)
}

// retried arms a failed look for its retry, or for its own wait when that is sooner.
func (w *watch) retried(l Look) Look {
	if !l.Failed {
		w.failures = 0
		return l
	}
	d := retryDelay(w.failures)
	w.failures++
	if !l.Armed || d < l.Next {
		l.Next, l.Armed = d, true
	}
	return l
}

// arm replaces the session's timer with what its last look said.
func (c *Clock) arm(w *watch, l Look) {
	w.stop()
	if l.Armed && w.pages > 0 && !c.closed {
		w.stop = c.after(l.Next, func() { c.Wake(w.s.ID) })
	}
}

func (c *Clock) leave(w *watch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w.pages--
	if w.pages > 0 {
		return
	}
	w.stop()
	if !w.running {
		delete(c.sessions, w.s.ID)
	}
}
