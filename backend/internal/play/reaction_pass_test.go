package play

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/db"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dbtest"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The server itself passes a reaction nobody answers, from the streams of the session (RN-31). The stream's timer is moved by
// hand: a test reads how long the stream asked to wait, moves the service's clock and fires it. These tests need the database.

// passClock stands in for the streams' timer of the reactions.
type passClock struct{ timers chan passTimer }

type passTimer struct {
	wait time.Duration
	fire chan time.Time
}

// passing takes the timer of the streams that open from now on.
func passing(h *harness) passClock {
	c := passClock{timers: make(chan passTimer, 64)}
	h.svc.live.PassAfter = func(d time.Duration) <-chan time.Time {
		tm := passTimer{wait: d, fire: make(chan time.Time, 1)}
		c.timers <- tm
		return tm.fire
	}
	return c
}

// next is the next timer a stream starts, which must be of the wait want.
func (c passClock) next(t *testing.T, want time.Duration) passTimer {
	t.Helper()
	select {
	case tm := <-c.timers:
		if (tm.wait - want).Abs() > 50*time.Millisecond {
			t.Errorf("the stream waits %v, want %v", tm.wait, want)
		}
		return tm
	case <-time.After(waitLimit):
		t.Fatal("no stream started a wait for a reaction")
		return passTimer{}
	}
}

// elapse moves the service's clock on and fires the timer.
func elapse(h *harness, d time.Duration, timers ...passTimer) {
	h.clock.advance(d)
	for _, tm := range timers {
		tm.fire <- h.clock.Now()
	}
}

// joined opens u's stream and reads its `ready`.
func (a *armed) joined(t *testing.T, u *user) *watcher {
	t.Helper()
	w := u.watch(t, a.campaignID)
	w.ready(t)
	return w
}

// sawChange waits for the stream to forward a change of the combat: it forwards only after its own look is over.
func sawChange(t *testing.T, w *watcher) {
	t.Helper()
	waitFor(t, w, func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetEncounterChanged() != nil })
}

// waitFor reads the stream up to the first change that is says is the one.
func waitFor(t *testing.T, w *watcher, is func(*playv1.WatchGameSessionResponse) bool) {
	t.Helper()
	for !is(w.nextChange(t)) {
		continue
	}
}

// unpassed is how many windows and offers of a player's character still wait, as the master reads them.
func (a *armed) unpassed(t *testing.T) (n int) {
	t.Helper()
	for _, w := range a.windows(t, a.master) {
		if w.GetOpenedAt() != nil {
			n++
		}
	}
	return n
}

var anID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// left is what the passes left in the database after the first `after` events, ids apart: the events with their author, the
// windows and the offers. `alone` is left out: only the server's own pass sets it.
func (a *armed) left(t *testing.T, after int) string {
	t.Helper()
	var out []string
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`SELECT kind || ' by ' || CASE WHEN actor_user_id::text = $1 THEN 'the master' ELSE 'another' END || ' ' || payload::text FROM session_events WHERE seq > $2 ORDER BY seq`, []any{a.master.id, after}},
		{`SELECT kind || ' ' || status || ' ' || coalesce((outcome - 'alone')::text, '') FROM reaction_windows ORDER BY seq`, nil},
		{`SELECT state FROM opportunity_offers ORDER BY created_at, id`, nil},
	} {
		rows, err := a.h.pool.Query(t.Context(), q.sql, q.args...)
		if err != nil {
			t.Fatalf("read what the pass left: %v", err)
		}
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatalf("read what the pass left: %v", err)
			}
			out = append(out, anID.ReplaceAllString(line, "#"))
		}
		rows.Close()
	}
	return strings.Join(out, "\n")
}

// passByHand is the master's own "Deixar passar" of everything that waits.
func (a *armed) passByHand(t *testing.T) {
	t.Helper()
	e := a.get(t, a.master)
	for _, w := range a.windows(t, a.master) {
		switch {
		case w.GetOpenedAt() == nil:
		case w.GetKind() == oppKind:
			if _, err := a.master.combat.SkipOpportunity(t.Context(), connect.NewRequest(&playv1.SkipOpportunityRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), OpportunityOfferId: w.GetId(), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("SkipOpportunity() error = %v", err)
			}
		default:
			a.mustAnswer(t, a.master, e, w.GetId(), passAnswer)
		}
	}
}

// passed makes a table, passes what waits in it and says what the pass left.
func passed(t *testing.T, table func(t *testing.T) (*armed, *user), pass func(a *armed, streamer *user)) string {
	t.Helper()
	a, streamer := table(t)
	if a.unpassed(t) == 0 {
		t.Fatal("nothing waits")
	}
	after := a.countOf(t, `SELECT coalesce(max(seq), 0) FROM session_events`)
	pass(a, streamer)
	if n := a.unpassed(t); n != 0 {
		t.Fatalf("%d wait(s) left", n)
	}
	return a.left(t, after)
}

// passByStream has streamer's stream pass what waits: not a second before 32 s, and at 32 s.
func (a *armed) passByStream(t *testing.T, streamer *user) {
	t.Helper()
	clock := passing(a.h)
	w := a.joined(t, streamer)
	n := a.unpassed(t)
	first := clock.next(t, 32*time.Second)
	elapse(a.h, 31*time.Second, first)
	second := clock.next(t, time.Second)
	if got := a.unpassed(t); got != n {
		t.Fatalf("a second early, %d of %d wait(s) are left", got, n)
	}
	elapse(a.h, time.Second, second)
	sawChange(t, w)
}

// passTables are the fights with something that waits, and the player whose stream passes it.
var passTables = map[string]func(t *testing.T) (*armed, *user){
	"a plain window": counterspellTable, "a readied spell": readiedSpellTable, "a feature": featureWindowTable, "offers": offersTable,
}

func counterspellTable(t *testing.T) (*armed, *user) {
	t.Helper()
	a, _ := missilesToCounter(t, 19)
	return a, a.caio
}

func readiedSpellTable(t *testing.T) (*armed, *user) {
	t.Helper()
	a := newCasters(t)
	a.mustFire(t, a.readyForRelease(t, magicMissileSpell, 1, "Goblin"), "Pensantus")
	return a, a.caio
}

func featureWindowTable(t *testing.T) (*armed, *user) {
	t.Helper()
	m := haloTable(t)
	m.haloWindow(t)
	return m.armed, m.caio
}

func offersTable(t *testing.T) (*armed, *user) {
	t.Helper()
	c := offerCave(t)
	return c.armed, c.bia
}

// offerCave is the cave where a goblin walked out of the reach of the characters around it, whose offers wait.
func offerCave(t *testing.T) *cave {
	t.Helper()
	c := newCave(t)
	c.fight(t)
	c.moveOffering(t, "Goblin 1", 6, 8)
	c.onTurnOf(t, c.get(t, c.master), "Goblin 1")
	c.moveOffering(t, "Goblin 1", 9, 8)
	return c
}

// A plain window, a readied spell, a feature and an offer pass by the stream of a player who has nothing to do with them, 2 s
// after the screens' 30 s and not before, and leave what the master's own "Deixar passar" leaves, its author included.
func TestTheServerPassesAsTheMasterDoes(t *testing.T) {
	t.Parallel()
	for name, table := range passTables {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			byHand := passed(t, table, func(a *armed, _ *user) { a.passByHand(t) })
			byStream := passed(t, table, func(a *armed, streamer *user) { a.passByStream(t, streamer) })
			if byStream != byHand {
				t.Errorf("the server's pass left\n%s\nwant what the master's leaves\n%s", byStream, byHand)
			}
		})
	}
}

// A window its player marked passes 120 s after the mark, and 2 s.
func TestAMarkedWaitPassesAfterItsOwnTime(t *testing.T) {
	t.Parallel()
	a, e := missilesToCounter(t, 19)
	if err := a.markRolling(t, a.ana, e, a.windowOf(t, a.ana, counterKind).GetId()); err != nil {
		t.Fatalf("MarkReactionRolling() error = %v", err)
	}
	clock := passing(a.h)
	w := a.joined(t, a.caio)
	elapse(a.h, 122*time.Second, clock.next(t, 122*time.Second))
	sawChange(t, w)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left", n)
	}
}

// loudLog keeps what the service logs above DEBUG.
func loudLog(h *harness) func() string { return keptLog(h, slog.LevelInfo) }

// keptLog keeps what the service logs from level up.
func keptLog(h *harness, level slog.Level) func() string {
	var mu sync.Mutex
	var kept bytes.Buffer
	h.svc.logger = slog.New(slog.NewTextHandler(writerFunc(func(b []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return kept.Write(b)
	}), &slog.HandlerOptions{Level: level}))
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return kept.String()
	}
}

// Two streams whose waits end at the same moment: one pass, and the other's is an ordinary refusal, which is no line.
func TestTwoStreamsPassAWaitOnce(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	logged := loudLog(a.h)
	clock := passing(a.h)
	caio := a.joined(t, a.caio)
	first := clock.next(t, 32*time.Second)
	bia := a.joined(t, a.bia)
	second := clock.next(t, 32*time.Second)
	elapse(a.h, 32*time.Second, first, second)
	sawChange(t, caio)
	sawChange(t, bia)
	if n := a.countOf(t, `SELECT count(*) FROM session_events WHERE kind = 'reaction_answered'`); n != 1 {
		t.Errorf("%d answers written, want one", n)
	}
	if got := logged(); got != "" {
		t.Errorf("logged above DEBUG:\n%s", got)
	}
}

// A stream that connects after the wait is over, while another watched all along, does not hold it: it passes on time.
func TestAStreamThatConnectsLateDoesNotHoldTheWait(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	clock := passing(a.h)
	watched := a.joined(t, a.caio)
	first := clock.next(t, 32*time.Second)
	a.h.clock.advance(40 * time.Second)
	a.joined(t, a.bia)
	clock.next(t, 32*time.Second) // the late one waits a fresh wait of its own
	elapse(a.h, 0, first)
	sawChange(t, watched)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left", n)
	}
}

// A wait that ended with nobody watching begins again when the first stream connects.
func TestAWaitThatNobodyWatchedBeginsAgain(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	a.h.clock.advance(time.Hour)
	clock := passing(a.h)
	w := a.joined(t, a.caio)
	first := clock.next(t, 32*time.Second)
	if n := a.unpassed(t); n == 0 {
		t.Fatal("the wait passed as soon as the stream connected")
	}
	elapse(a.h, 32*time.Second, first)
	sawChange(t, w)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left", n)
	}
}

// The master's repeated call for an open step of a readied window holds it past its 120 s, writes nothing else and, once it
// stops, lets it pass 30 s after the last one.
func TestTheMastersOpenStepHoldsAReadiedWait(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.readyForRelease(t, magicMissileSpell, 1, "Goblin")
	window := a.mustFire(t, e, "Pensantus")
	hold := func() {
		t.Helper()
		if err := a.markRolling(t, a.master, e, window.GetId()); err != nil {
			t.Fatalf("MarkReactionRolling() by the master error = %v", err)
		}
	}
	hold()
	clock := passing(a.h)
	w := a.joined(t, a.caio)
	first := clock.next(t, 122*time.Second)
	a.h.clock.advance(115 * time.Second)
	written := `SELECT (SELECT count(*) FROM session_events) + (SELECT max(hint_seq) FROM game_sessions) + (SELECT max(revision) FROM encounters)`
	before := a.countOf(t, written)
	hold()
	if after := a.countOf(t, written); after != before {
		t.Errorf("the repeated call wrote more than the moment: %d, then %d", before, after)
	}
	elapse(a.h, 7*time.Second, first)
	second := clock.next(t, 25*time.Second)
	if n := a.unpassed(t); n != 1 {
		t.Fatalf("%d wait(s) while the step is open, want one", n)
	}
	elapse(a.h, 25*time.Second, second)
	sawChange(t, w)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left after the step ended", n)
	}
}

// A wait the master's call holds is not tried before the hold is over: the stream asks for the later moment.
func TestAHeldWaitIsAskedForItsLaterMoment(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.readyForRelease(t, magicMissileSpell, 1, "Goblin")
	window := a.mustFire(t, e, "Pensantus")
	hold := func() {
		t.Helper()
		if err := a.markRolling(t, a.master, e, window.GetId()); err != nil {
			t.Fatalf("MarkReactionRolling() by the master error = %v", err)
		}
	}
	hold()
	a.h.clock.advance(100 * time.Second)
	hold()
	clock := passing(a.h)
	a.joined(t, a.caio)
	clock.next(t, 32*time.Second) // 22 s without the hold
}

// hookedDirectory is the campaigns' directory with a hook where a stream's look asks for the master: it has read the windows and
// has not passed any yet.
type hookedDirectory struct {
	CampaignDirectory
	hook atomic.Pointer[func() error]
}

func (d *hookedDirectory) MasterID(ctx context.Context, campaignID string) (string, error) {
	if f := d.hook.Load(); f != nil {
		if err := (*f)(); err != nil {
			return "", err
		}
	}
	return d.CampaignDirectory.MasterID(ctx, campaignID)
}

// hooked puts the hooked directory in front of the harness's, for the streams that open from now on.
func hooked(h *harness) *hookedDirectory {
	d := &hookedDirectory{CampaignDirectory: h.svc.campaigns}
	h.svc.campaigns = d
	return d
}

// A window answered between a stream's look and its pass, which now asks its second question, is not passed: the refusal is an
// ordinary one and writes no line.
func TestAWindowAnsweredBeforeItsPassKeepsItsSecondQuestion(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, monkThree)
	hit := a.mustAttack(t, a.master, e, "Goblin", shortBow, "Reator", disadvantage(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	const kind = playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES
	window := a.windowOf(t, a.ana, kind).GetId()
	logged := loudLog(a.h)
	directory := hooked(a.h)
	clock := passing(a.h)
	w := a.joined(t, a.caio)
	first := clock.next(t, 32*time.Second)
	answer := sync.OnceFunc(func() {
		if _, err := a.answerReaction(t, a.ana, e, window, func(r *playv1.AnswerReactionRequest) {
			r.Answer, r.Roll = playv1.ReactionChoice_REACTION_CHOICE_USE, &playv1.AnswerReactionRequest_Typed{Typed: 8}
		}); err != nil {
			t.Errorf("AnswerReaction() between the look and the pass: %v", err)
		}
	})
	hook := func() error { answer(); return nil }
	directory.hook.Store(&hook)
	elapse(a.h, 32*time.Second, first)
	sawChange(t, w) // forwarded once the look, with its pass, is over
	if q := a.windowOf(t, a.ana, kind); q == nil || !q.GetSecondStep() {
		t.Errorf("the monk's window = %v, want the throw back still asked", q)
	}
	if got := logged(); got != "" {
		t.Errorf("logged above DEBUG:\n%s", got)
	}
}

// A stream whose looks fail tries again at each heartbeat, writes one ERROR line and then WARN ones, and passes on once they work.
func TestAStreamsFailuresAreTriedAgainAtTheNextHeartbeat(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	logged := loudLog(a.h)
	directory := hooked(a.h)
	down := func() error { return errors.New("the directory is down") }
	directory.hook.Store(&down)
	clock := passing(a.h)
	a.h.svc.live.Heartbeat = 10 * time.Millisecond
	w := a.joined(t, a.caio)
	const line = `msg="play: cannot pass a reaction by itself"`
	for beats := 0; strings.Count(logged(), "level=WARN "+line) < 2; beats++ {
		if beats == 500 {
			t.Fatalf("no second WARN line after %d heartbeats:\n%s", beats, logged())
		}
		w.next(t)
	}
	directory.hook.Store(nil)
	clock.next(t, 32*time.Second) // the next heartbeat's look works and waits for what is to come
	if n := strings.Count(logged(), "level=ERROR "+line); n != 1 {
		t.Errorf("%d ERROR lines, want one:\n%s", n, logged())
	}
}

// A look with nothing waiting asks the database one question and reads no combat.
func TestALookWithNothingWaitingAsksOneQuestion(t *testing.T) {
	t.Parallel()
	a, _ := reactorFight(t, monkThree)
	g := &passGate{s: a.h.svc, campaignID: a.campaignID, since: a.h.svc.now()}
	ctx := logging.WithRequest(t.Context(), logging.NewRequestID(), "")
	if err := g.passOver(ctx); err != nil {
		t.Fatalf("passOver() error = %v", err)
	}
	line := logging.CloseRequest(ctx)
	if !slices.ContainsFunc(line, func(a slog.Attr) bool { return a.Equal(slog.Int("db_queries", 1)) }) {
		t.Errorf("the look's queries = %v, want one", line)
	}
}

// A window its player marks between a stream's look and its pass is not passed: the pass is refused without a line, and the
// window passes at the marked wait's own time.
func TestAWindowMarkedBeforeItsPassWaitsItsMarkedTime(t *testing.T) {
	t.Parallel()
	a, e := missilesToCounter(t, 19)
	window := a.windowOf(t, a.ana, counterKind).GetId()
	logged := loudLog(a.h)
	directory := hooked(a.h)
	clock := passing(a.h)
	a.h.svc.live.Heartbeat = 10 * time.Millisecond // the mark tells this stream nothing: its next heartbeat looks again
	w := a.joined(t, a.caio)
	first := clock.next(t, 32*time.Second)
	mark := sync.OnceFunc(func() {
		if err := a.markRolling(t, a.ana, e, window); err != nil {
			t.Errorf("MarkReactionRolling() between the look and the pass: %v", err)
		}
	})
	hook := func() error { mark(); return nil }
	directory.hook.Store(&hook)
	const written = `SELECT coalesce(max(seq), 0) FROM session_events`
	after := a.countOf(t, written)
	elapse(a.h, 32*time.Second, first)
	// The mark was at 32 s, so its wait ends 120 s later, and the server's 2 s.
	second := clock.next(t, 122*time.Second)
	if n := a.unpassed(t); n != 1 {
		t.Fatalf("%d wait(s) after the mark, want the window still open", n)
	}
	if n := a.countOf(t, written); n != after {
		t.Errorf("session events after the refused pass: %d, want %d", n, after)
	}
	if got := logged(); got != "" {
		t.Errorf("logged above DEBUG:\n%s", got)
	}
	elapse(a.h, 122*time.Second, second)
	sawChange(t, w)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left after the marked wait", n)
	}
}

// The master's page says again that its step is open between a stream's look and its pass: the pass is refused without a line,
// nothing is told, and the window passes 30 s after that call, and 2 s.
func TestAReadiedWindowHeldBeforeItsPassWaitsItsHeldTime(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.readyForRelease(t, magicMissileSpell, 1, "Goblin")
	window := a.mustFire(t, e, "Pensantus").GetId()
	hold := func() {
		if err := a.markRolling(t, a.master, e, window); err != nil {
			t.Errorf("MarkReactionRolling() by the master: %v", err)
		}
	}
	hold() // the first call begins the wait, so the later one is no new mark
	logged := loudLog(a.h)
	directory := hooked(a.h)
	clock := passing(a.h)
	a.h.svc.live.Heartbeat = 10 * time.Millisecond // the repeated call tells nothing: the next heartbeat looks again
	w := a.joined(t, a.caio)
	first := clock.next(t, 122*time.Second)
	again := sync.OnceFunc(hold)
	hook := func() error { again(); return nil }
	directory.hook.Store(&hook)
	after := a.lastSeq(t)
	elapse(a.h, 122*time.Second, first)
	second := armedOn(t, w, clock, 32*time.Second)
	a.wantTable(t, after, 1, 0, 0)
	if got := logged(); got != "" {
		t.Errorf("logged above DEBUG:\n%s", got)
	}
	elapse(a.h, 32*time.Second, second)
	sawChange(t, w)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left after the held wait", n)
	}
}

// A window passed and taken back between a look and its pass waits from the undo. Even when that new wait is over too, the try
// of the old one is refused: it is another start. The look is made by hand, as a stream would look again and pass the new wait.
func TestTheServersTryOfAWaitThatBeganAgainIsRefused(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.readyThenPass(t, nil)
	window := a.mustFire(t, e, "Toren").GetId()
	logged := loudLog(a.h)
	directory := hooked(a.h)
	g := gateOf(a.h, a.campaignID)
	a.h.clock.advance(32 * time.Second)
	after := 0
	again := sync.OnceFunc(func() {
		a.mustAnswer(t, a.master, e, window, passAnswer)
		a.undoLast(t, a.get(t, a.master))
		a.h.clock.advance(32 * time.Second) // the new start's wait is over before the try
		after = a.lastSeq(t)
	})
	hook := func() error { again(); return nil }
	directory.hook.Store(&hook)
	g.look(t.Context())
	directory.hook.Store(nil)
	if after == 0 {
		t.Fatal("the look did not ask for the master")
	}
	if n, written := a.unpassed(t), a.lastSeq(t); n != 1 || written != after {
		t.Errorf("%d wait(s) and event %d after the refused try, want the window open and event %d", n, written, after)
	}
	if got := logged(); got != "" {
		t.Errorf("logged above DEBUG:\n%s", got)
	}
}

// A wait the stream was told of by no event is armed by the heartbeat whose hint number moved.
func TestAHeartbeatWithAMovedNumberArmsAWaitNoEventTold(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	exec := func(sql string) {
		t.Helper()
		if _, err := a.h.pool.Exec(t.Context(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE reaction_windows SET status = 'answered' WHERE status = 'open'`) // nothing waits for the first look
	clock := passing(a.h)
	a.h.svc.live.Heartbeat = 10 * time.Millisecond
	w := a.joined(t, a.caio)
	for w.next(t).GetHeartbeat() == nil { // the first look is over once the loop beats
		continue
	}
	exec(`UPDATE reaction_windows SET status = 'open' WHERE status = 'answered'`)
	exec(`UPDATE game_sessions SET hint_seq = hint_seq + 1`)
	armedOn(t, w, clock, 32*time.Second)
}

// A page that closes in the middle of its stream's look leaves the pass whole, and its hints are told.
func TestAPageThatClosesDuringAPassLeavesItWhole(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	directory := hooked(a.h)
	g := &passGate{s: a.h.svc, campaignID: a.campaignID, since: a.h.svc.now()}
	a.h.clock.advance(32 * time.Second)
	master := listen(t, a.h, a.campaignID, a.master.id, true)
	page, closePage := context.WithCancel(t.Context())
	hook := func() error { closePage(); return nil }
	directory.hook.Store(&hook)
	g.look(page)
	if page.Err() == nil {
		t.Fatal("the page did not close during the look")
	}
	directory.hook.Store(nil)
	if n := a.unpassed(t); n != 0 {
		t.Errorf("%d wait(s) left", n)
	}
	if !slices.ContainsFunc(master.heard(t, a.h), func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetReactionWindowClosed() != nil }) {
		t.Error("the master was not told that the window closed")
	}
}

// failingQueries gives the service a pool whose queries the test can fail, for what starts from now on.
func failingQueries(t *testing.T, h *harness) *dbtest.QueryFaults {
	t.Helper()
	faults := dbtest.NewQueryFaults(h.pool.Config().ConnConfig.Tracer)
	pool, err := db.NewPoolWith(t.Context(), h.pool.Config().ConnString(), func(pc *pgxpool.Config) {
		pc.MaxConns = 1
		pc.ConnConfig.Tracer = faults
	})
	if err != nil {
		t.Fatalf("NewPoolWith() error = %v", err)
	}
	t.Cleanup(pool.Close)
	h.svc.pool, h.svc.queries = pool, playdb.New(pool)
	return faults
}

// A pass whose write fails in the database writes the stream's one line, an ERROR the first time, and no line of the road's own.
func TestAPassThatCannotWriteIsOneLine(t *testing.T) {
	t.Parallel()
	a, _ := missilesToCounter(t, 19)
	logged := keptLog(a.h, slog.LevelDebug)
	faults := failingQueries(t, a.h)
	faults.Arm("CloseReactionWindow")
	clock := passing(a.h)
	a.h.svc.live.Heartbeat = 10 * time.Millisecond
	w := a.joined(t, a.caio)
	elapse(a.h, 32*time.Second, clock.next(t, 32*time.Second))
	const line = `msg="play: cannot pass a reaction by itself"`
	for beats := 0; !strings.Contains(logged(), "level=WARN "+line); beats++ {
		if beats == 500 {
			t.Fatalf("no WARN line after %d heartbeats:\n%s", beats, logged())
		}
		w.next(t)
	}
	got := logged()
	if failures, ours := strings.Count(got, `msg="play: cannot `), strings.Count(got, line); failures != ours || strings.Count(got, "level=ERROR ") != 1 {
		t.Errorf("%d failure lines of which %d the stream's, want all the stream's and one at ERROR:\n%s", failures, ours, got)
	}
	if first := got[strings.Index(got, line)-len("level=ERROR "):]; !strings.HasPrefix(first, "level=ERROR ") {
		t.Errorf("the first line is not at ERROR:\n%s", got)
	}
}
