package autopass

import (
	"sync"
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/platform/safego"
)

// The retry of a failed look: it doubles from the first delay up to the last, which then holds.
const firstRetry, lastRetry = 5 * time.Second, time.Minute

// Session is a game session whose waits a Clock watches.
type Session struct{ ID, CampaignID string }

// Look is what a look found. The service logs its errors.
type Look struct {
	Next  time.Duration // in how long the soonest wait is due, when Armed
	Armed bool
	// Failed: something must be tried again. Begun: a first look did its part, so first is not asked again.
	Failed, Begun bool
}

// Clock keeps a timer for each session with a connected page. The looks of a connected session never overlap.
type Clock struct {
	mu       sync.Mutex
	after    func(time.Duration, func()) func()
	look     func(s Session, first bool) Look
	sessions map[string]*watch
}

type watch struct {
	s               Session
	pages, failures int
	seq             int64
	first           bool
	wakes           int        // counts the looks asked at once
	looking         sync.Mutex // held for the length of a look
	stop            func()     // the armed timer's
}

// NewClock makes a Clock. Every look runs from after, which runs f once, d from now, off the caller's goroutine, and returns
// its stop. nil means time.AfterFunc.
func NewClock(after func(d time.Duration, f func()) (stop func()), look func(Session, bool) Look) *Clock {
	if after == nil {
		after = func(d time.Duration, f func()) func() {
			t := time.AfterFunc(d, f)
			return func() { t.Stop() }
		}
	}
	return &Clock{after: after, look: look, sessions: map[string]*watch{}}
}

// Join records a connected page that read the number seq. The page's leave is safe to call more than once.
func (c *Clock) Join(s Session, seq int64) (leave func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := c.sessions[s.ID]
	if w == nil {
		w = &watch{s: s, seq: -1, first: true, stop: func() {}}
		c.sessions[s.ID] = w
	}
	w.pages++
	c.seen(w, seq)
	return sync.OnceFunc(func() { c.leave(w) })
}

// Seen takes the number a heartbeat or a committed write of the session read, and looks at once if it is a new one.
func (c *Clock) Seen(sessionID string, seq int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w := c.sessions[sessionID]; w != nil {
		c.seen(w, seq)
	}
}

// Close stops every timer. The clock arms none after it.
func (c *Clock) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, w := range c.sessions {
		w.stop()
	}
	c.after = func(time.Duration, func()) func() { return func() {} }
}

// seen and arm are called with the mutex held.
func (c *Clock) seen(w *watch, seq int64) {
	if seq != w.seq {
		w.seq = seq
		w.wakes++
		c.arm(w, 0)
	}
}

func (c *Clock) arm(w *watch, d time.Duration) {
	w.stop()
	w.stop = c.after(d, func() { c.run(w) })
}

func (c *Clock) run(w *watch) {
	w.looking.Lock()
	defer w.looking.Unlock()
	c.mu.Lock()
	first, wakes, pages := w.first, w.wakes, w.pages
	c.mu.Unlock()
	if pages == 0 {
		return
	}
	l := c.try(w.s, first)
	c.mu.Lock()
	defer c.mu.Unlock()
	w.first = first && !l.Begun
	if l.Failed {
		retry := min(firstRetry<<min(w.failures, 4), lastRetry)
		w.failures++
		if !l.Armed || retry < l.Next {
			l.Next, l.Armed = retry, true
		}
	} else {
		w.failures = 0
	}
	// A look asked at once during this one has its own timer, which this one must not replace.
	if w.pages > 0 && l.Armed && wakes == w.wakes {
		c.arm(w, l.Next)
	}
}

// try is a look whose panic is a failure, so that it is retried.
func (c *Clock) try(s Session, first bool) (l Look) {
	defer safego.Recover(nil, "the look of a reaction clock", func() { l = Look{Failed: true} })
	return c.look(s, first)
}

func (c *Clock) leave(w *watch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w.pages--; w.pages == 0 {
		w.stop()
		delete(c.sessions, w.s.ID)
	}
}
