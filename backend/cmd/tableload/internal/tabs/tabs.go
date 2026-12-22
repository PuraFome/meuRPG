// Package tabs is one browser tab of the live session page, as far as the
// server can tell: it keeps the stream open and reads what the page reads, when
// the page would.
package tabs

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"

	"github.com/PuraFome/meuRPG/backend/internal/platform/safego"
)

// Read is one thing the page reads.
type Read string

// The reads. Those that need an id say which.
const (
	Campaign     Read = "campaign"
	LiveSession  Read = "live session"
	LeftImages   Read = "left images"
	Encounter    Read = "encounter"
	Log          Read = "combat log"
	Scene        Read = "scene"
	Puzzles      Read = "puzzles"
	Puzzle       Read = "puzzle" // the puzzle's id
	Notes        Read = "notes"
	Conversation Read = "conversation"
	Favor        Read = "favor"
	Traps        Read = "traps"
	TrapDamages  Read = "trap damages"
	Map          Read = "map" // the map's id
	Vision       Read = "vision"
	Image        Read = "image" // the image's url
	Maps         Read = "maps"
	TableScreen  Read = "table screen"
	PartyInfo    Read = "party info"
	Sheet        Read = "sheet"
	Casts        Read = "casts"
	HeldRolls    Read = "held rolls"
	GroupCheck   Read = "group check"
	FreeRolls    Read = "free rolls"
	Revivify     Read = "revivify"
	OpenSessions Read = "open sessions"
)

// Copy is what the page holds of what it read, as far as the hints need it.
type Copy struct {
	EncounterID        string // empty without an open combat
	Revision           int32
	Theatre            bool
	Combatants, Tokens map[string]bool
	MapID              string // the session's current map
}

// Page reads for a tab and keeps the copy. It is safe for concurrent use.
type Page interface {
	// Do reads and returns when the answer is in; a failure is the report's to
	// show, not the tab's.
	Do(ctx context.Context, what Read, id string)
	Copy() Copy
	// Advance moves the combat's revision: a turn applied in place.
	Advance(revision int32)
}

// Stream is the server stream, as connect gives it.
type Stream interface {
	Receive() bool
	Msg() *message
	Err() error
	Close() error
}

// Config is what a tab is made of.
type Config struct {
	Master bool
	Page   Page
	Open   func(context.Context) (Stream, error)
	// Random is the backoff's jitter, from 0 to 1.
	Random func() float64
}

// Stats is what a tab's stream did.
type Stats struct{ Hints, Reopened int }

// The page's timings (live-stream.ts, live-session-loader.ts, open-sessions.ts).
const (
	visionDebounce = 120 * time.Millisecond
	deadStream     = 60 * time.Second
	backoffMax     = 30 * time.Second
	pollEvery      = 30 * time.Second
	readTimeout    = 30 * time.Second
	midJitter      = 0.5 // no jitter up or down
)

// Tab is one tab. Run it once.
type Tab struct {
	page     Page
	open     func(context.Context) (Stream, error)
	random   func() float64
	isMaster bool

	// Owned by the stream's goroutine.
	ctx      context.Context
	current  string
	familiar map[string]string
	ended    bool
	opened   bool

	seen            atomic.Int64
	catching        atomic.Bool
	visionDue       atomic.Bool
	details         sync.Once
	wg              sync.WaitGroup
	hints, reopened atomic.Int64
}

// New returns a tab.
func New(cfg Config) *Tab {
	random := cfg.Random
	if random == nil {
		random = func() float64 { return midJitter }
	}
	return &Tab{page: cfg.Page, open: cfg.Open, random: random, isMaster: cfg.Master, familiar: map[string]string{}}
}

// Stats returns what the stream did so far.
func (t *Tab) Stats() Stats {
	return Stats{Hints: int(t.hints.Load()), Reopened: int(t.reopened.Load())}
}

// Run keeps the tab open until ctx ends or the session does. It returns when
// the stream is closed and the reads in the air are answered.
func (t *Tab) Run(ctx context.Context) {
	t.ctx = ctx
	defer t.wg.Wait()
	polling, stop := context.WithCancel(ctx)
	defer stop()
	t.spawn("poll the open sessions", func() { t.poll(polling) })
	t.read(Campaign)
	for attempt := 0; ctx.Err() == nil && !t.ended; attempt++ {
		ready, err := t.follow(ctx)
		if t.ended || ctx.Err() != nil || final(err) {
			return
		}
		if ready {
			attempt = 0
		}
		select {
		case <-ctx.Done():
		case <-time.After(t.backoff(attempt)):
		}
	}
}

// follow reads one stream to its end and says whether it got to ready.
func (t *Tab) follow(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dead := time.AfterFunc(deadStream, cancel)
	defer dead.Stop()
	stream, err := t.open(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = stream.Close() }()
	if t.opened {
		t.reopened.Add(1)
	}
	t.opened = true
	ready := false
	for !t.ended && stream.Receive() {
		dead.Reset(deadStream)
		m := stream.Msg()
		t.hints.Add(1)
		ready = ready || m.GetReady() != nil
		t.apply(m)
	}
	return ready, stream.Err()
}

func (t *Tab) apply(m *message) {
	field := m.ProtoReflect().WhichOneof(m.ProtoReflect().Descriptor().Oneofs().ByName("event"))
	if field == nil {
		return
	}
	if hint, ok := Hints[field.Name()]; ok {
		hint.apply(t, m)
	}
}

// final reports whether the server will never give this stream.
func final(err error) bool {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound, connect.CodeUnauthenticated, connect.CodePermissionDenied, connect.CodeFailedPrecondition:
		return true
	default:
		return false
	}
}

// backoff is live-stream.ts's backoffDelay: 1 s doubling to 30 s, ±20 %.
func (t *Tab) backoff(attempt int) time.Duration {
	base := min(backoffMax, time.Second<<min(attempt, 5))
	return min(backoffMax, time.Duration(float64(base)*(0.8+0.4*t.random())))
}

func (t *Tab) spawn(name string, f func()) {
	t.wg.Add(1)
	safego.Go(nil, name, func() { defer t.wg.Done(); f() }, func() {})
}

// do reads once. A read already sent is not cut off when the tab closes.
func (t *Tab) do(what Read, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.ctx), readTimeout)
	defer cancel()
	t.page.Do(ctx, what, id)
}

func (t *Tab) read(what ...Read) {
	for _, r := range what {
		t.readID(r, "")
	}
}

func (t *Tab) readID(what Read, id string) {
	t.spawn(string(what), func() { t.do(what, id) })
}

func (t *Tab) master(what Read) {
	if t.isMaster {
		t.read(what)
	}
}

// scheduleVision makes one vision read of a burst of hints.
func (t *Tab) scheduleVision() {
	if !t.visionDue.CompareAndSwap(false, true) {
		return
	}
	ctx := t.ctx
	t.spawn("vision", func() {
		select {
		case <-ctx.Done():
		case <-time.After(visionDebounce):
			t.visionDue.Store(false)
			t.do(Vision, "")
		}
	})
}

// readAll is what a ready reads, and a heartbeat that is ahead (readSnapshot
// and readAll of the page): the snapshot first, then the rest at once. done,
// when not nil, is called after the snapshot.
func (t *Tab) readAll(done func()) {
	t.read(Conversation, Favor, Traps)
	t.scheduleVision()
	t.spawn("snapshot", func() {
		t.do(LiveSession, "")
		rest := []Read{LeftImages, Encounter, Scene, Puzzles, Log, FreeRolls, HeldRolls, GroupCheck, Revivify, Casts, Map}
		if t.isMaster {
			rest = append(rest, Maps, TableScreen)
		} else {
			rest = append(rest, Notes)
		}
		t.details.Do(func() {
			if t.isMaster {
				rest = append(rest, PartyInfo)
			} else {
				rest = append(rest, Sheet)
			}
		})
		t.read(rest...)
		if done != nil {
			done()
		}
	})
}

// heartbeat reads again, once, when the session's number is ahead.
func (t *Tab) heartbeat(seq int64) {
	if seq <= t.seen.Load() || !t.catching.CompareAndSwap(false, true) {
		return
	}
	t.readAll(func() {
		t.seen.Store(seq)
		t.catching.Store(false)
	})
}

// poll is open-sessions.ts's: now, and 30 s after each answer.
func (t *Tab) poll(ctx context.Context) {
	for ctx.Err() == nil {
		t.do(OpenSessions, "")
		select {
		case <-ctx.Done():
		case <-time.After(pollEvery):
		}
	}
}
