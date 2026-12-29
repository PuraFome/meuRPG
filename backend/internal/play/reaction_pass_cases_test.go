package play

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
)

// The server's own pass of a reaction (RN-31) in the fights a table can get into: what the table sees of each wait, before and
// after. These tests need the database.

// lastSeq is the newest event of the database, 0 for none.
func (a *armed) lastSeq(t *testing.T) int {
	t.Helper()
	return a.countOf(t, `SELECT coalesce(max(seq), 0) FROM session_events`)
}

// wantTable checks what the table sees after the event `after`: the windows and offers still waiting, the reactions spent, the
// lines written and the windows recorded as passed alone.
func (a *armed) wantTable(t *testing.T, after, waiting, lines, alone int) {
	t.Helper()
	var spent []string
	for _, c := range a.get(t, a.master).GetCombatants() {
		if c.GetReactionUsed() {
			spent = append(spent, c.GetLabel())
		}
	}
	got := fmt.Sprintf("waiting %d, spent %v, lines %d, alone %d", a.unpassed(t), spent,
		a.countOf(t, `SELECT count(*) FROM session_events WHERE seq > $1`, after),
		a.countOf(t, `SELECT count(*) FROM reaction_windows WHERE outcome->>'alone' = 'true'`))
	if want := fmt.Sprintf("waiting %d, spent [], lines %d, alone %d", waiting, lines, alone); got != want {
		t.Errorf("the table sees %q, want %q", got, want)
	}
}

// passesAt32 has the stream that asked for first pass its wait: nothing a second before the 32 s, and at them.
func (a *armed) passesAt32(t *testing.T, w *watcher, c passClock, first passTimer) {
	t.Helper()
	n, after := a.unpassed(t), a.lastSeq(t)
	elapse(a.h, 31*time.Second, first)
	second := c.next(t, time.Second)
	if got := a.unpassed(t); got != n || a.lastSeq(t) != after {
		t.Fatalf("a second early, %d of %d wait(s) are left", got, n)
	}
	elapse(a.h, time.Second, second)
	sawChange(t, w)
}

// Two windows of one group, the monk's and then the wizard's: each waits its own whole time and is passed by itself.
func TestEachWindowOfOneGroupWaitsItsOwnWholeTime(t *testing.T) {
	t.Parallel()
	r, _ := slowFallRig(t, 4, "6d6", true, fiveSixTimes()...)
	r.torenFalls(t)
	after := r.lastSeq(t)
	clock := passing(r.h)
	w := r.joined(t, r.bia)
	r.passesAt32(t, w, clock, clock.next(t, 32*time.Second))
	r.wantTable(t, after, 1, 1, 1)
	if r.windowOf(t, r.caio, slowFallKind) != nil || r.windowOf(t, r.ana, featherKind).GetOpenedAt() == nil {
		t.Error("want the monk's window gone and the wizard's asked")
	}
	r.passesAt32(t, w, clock, clock.next(t, 32*time.Second))
	r.wantTable(t, after, 0, 2, 2)
}

// An offer the server passed and the master took back is offered again, waits its own time again and is passed again.
func TestAnOfferTheServerPassedIsPassedAgainAfterAnUndo(t *testing.T) {
	t.Parallel()
	a, bia := offersTable(t)
	offers := a.unpassed(t)
	after := a.lastSeq(t)
	clock := passing(a.h)
	w := a.joined(t, bia)
	a.passesAt32(t, w, clock, clock.next(t, 32*time.Second))
	for a.unpassed(t) > 0 { // one change for each offer: the stream has passed them all in one look
		sawChange(t, w)
	}
	a.wantTable(t, after, 0, offers, 0)
	e := a.get(t, a.master)
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	a.wantTable(t, after, 1, offers+1, 0)
	a.passesAt32(t, w, clock, clock.next(t, 32*time.Second))
	a.wantTable(t, after, 0, offers+2, 0)
}

// A readied window held for a die's question has no wait. When the action it held is dropped, it is asked again and waits a
// whole time from then, whatever it had waited before.
func TestAReadiedWindowAskedAgainAfterADropWaitsAfresh(t *testing.T) {
	t.Parallel()
	q := askReadied(t, readiedAxe)
	clock := passing(q.h)
	w := q.joined(t, q.bia)
	q.h.clock.advance(2 * time.Minute)
	targetLosses[0].lose(t, q)
	after := q.lastSeq(t)
	first := clock.next(t, 32*time.Second)
	q.wantTable(t, after, 1, 0, 0)
	q.passesAt32(t, w, clock, first)
	q.wantTable(t, after, 0, 1, 1)
}

// The reactor asked first, whose window never passes, leaves the fight: the next one's wait starts then, and it is passed
// after a whole time.
func TestTheWindowOfTheReactorAskedAfterOneThatLeftIsPassed(t *testing.T) {
	t.Parallel()
	a, e := missilesToCounter(t, 2)
	clock := passing(a.h)
	w := a.joined(t, a.bia)
	a.h.clock.advance(2 * time.Minute)
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Aliado"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	after := a.lastSeq(t)
	first := clock.next(t, 32*time.Second)
	a.wantTable(t, after, 1, 0, 0)
	a.passesAt32(t, w, clock, first)
	a.wantTable(t, after, 0, 2, 1) // the pass and the spell it held
}

// instance is a second Service on the harness's database, as a restart or another server would be: its own streams, hub and
// timers, and nothing in memory of what the first one did. It returns it as a harness, to move its timers by hand, and how a
// user opens a stream on it.
func instance(t *testing.T, h *harness) (*harness, func(u *user, campaignID string) *watcher) {
	t.Helper()
	live := LiveConfig{Heartbeat: 20 * time.Millisecond} // what the first one does tells this one nothing but the hint number
	svc, err := New(Config{
		Messages: MessagesConfig{Profiles: h.users, Voice: h.voice}, Pool: h.pool, Sheets: h.chars, Vitals: h.vitals,
		Campaigns: h.camps, Maps: h.vision, Roster: h.chars, Dice: testDice{h.camps}, Defaults: h.camps, Roller: h.roller, Live: live,
		Logger: failureLog(t), Now: h.clock.Now,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	mux := http.NewServeMux()
	svc.Mount(mux.Handle, testSessions, h.camps)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Cleanup(svc.Close) // end the streams first, so the server can close
	return &harness{t: t, svc: svc, clock: h.clock}, func(u *user, campaignID string) *watcher {
		t.Helper()
		c := &http.Client{Transport: userTransport{userID: u.id, next: server.Client().Transport}}
		w := watchWith(t, playv1connect.NewPlayServiceClient(c, server.URL), campaignID)
		w.ready(t)
		return w
	}
}

// armedOn reads w, heartbeats included so that the stream goes on, until a stream starts a timer of the wait want.
func armedOn(t *testing.T, w *watcher, c passClock, want time.Duration) passTimer {
	t.Helper()
	late := time.After(waitLimit) // one limit for the whole loop: the heartbeats never stop
	for {
		select {
		case tm := <-c.timers:
			if (tm.wait - want).Abs() > 50*time.Millisecond {
				t.Errorf("the stream waits %v, want %v", tm.wait, want)
			}
			return tm
		case _, open := <-w.events:
			if !open {
				t.Fatal("the stream ended")
			}
		case <-late:
			t.Fatal("no stream started a wait for a reaction")
		}
	}
}

// passedOn waits for w, of another instance, to tell of a change: one that its own pass made, as it hears no other. The
// heartbeats never stop, so the limit is one for the whole wait.
func passedOn(t *testing.T, w *watcher) {
	t.Helper()
	late := time.After(waitLimit)
	for {
		select {
		case ev, open := <-w.events:
			if !open {
				t.Fatal("the stream ended")
			}
			if ev.GetEncounterChanged() != nil {
				return
			}
		case <-late:
			t.Fatal("the stream told of no pass")
		}
	}
}

// A service that starts before the end of a wait passes it on time, and one that starts after its end gives it a whole time.
func TestANewServiceKeepsAWaitOrBeginsItAgain(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ before, left time.Duration }{
		"before the end": {10 * time.Second, 22 * time.Second},
		"after the end":  {40 * time.Second, 32 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, _ := missilesToCounter(t, 19)
			after := a.lastSeq(t)
			a.h.clock.advance(c.before)
			restarted, watch := instance(t, a.h)
			clock := passing(restarted)
			w := watch(a.caio, a.campaignID)
			first := armedOn(t, w, clock, c.left)
			elapse(restarted, c.left-time.Second, first)
			second := armedOn(t, w, clock, time.Second)
			a.wantTable(t, after, 1, 0, 0)
			elapse(restarted, time.Second, second)
			passedOn(t, w)
			a.wantTable(t, after, 0, 1, 1)
		})
	}
}

// With no stream on the instance where the fight goes on and one on another, the other passes the wait, on time: it watched
// since before the window was made and heard of it by its heartbeat.
func TestAStreamOnAnotherInstancePassesAWait(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, monkThree)
	other, watch := instance(t, a.h)
	clock := passing(other)
	w := watch(a.caio, a.campaignID)
	hit := a.mustAttack(t, a.master, e, "Goblin", shortBow, "Reator", disadvantage(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	after := a.lastSeq(t)
	first := armedOn(t, w, clock, 32*time.Second)
	elapse(other, 31*time.Second, first)
	second := armedOn(t, w, clock, time.Second)
	a.wantTable(t, after, 1, 0, 0)
	elapse(other, time.Second, second)
	passedOn(t, w)
	a.wantTable(t, after, 0, 2, 1) // the pass and the damage it held
}

// waitsOf is the windows and offers that wait, as the master reads them.
func (a *armed) waitsOf(t *testing.T) (waits []*playv1.ReactionWindow) {
	t.Helper()
	for _, w := range a.windows(t, a.master) {
		if w.GetOpenedAt() != nil {
			waits = append(waits, w)
		}
	}
	return waits
}

// The master's own tap comes between a stream's look and its try: the try is refused without a line, and nothing is done twice.
func TestTheServersTryAfterTheMastersTapDoesNothing(t *testing.T) {
	t.Parallel()
	a, streamer := counterspellTable(t)
	window := a.windowOf(t, a.ana, counterKind).GetId()
	encounterID := a.get(t, a.master).GetId()
	after := a.lastSeq(t)
	logged := loudLog(a.h)
	directory := hooked(a.h)
	clock := passing(a.h)
	w := a.joined(t, streamer)
	first := clock.next(t, 32*time.Second)
	tap := sync.OnceFunc(func() {
		if _, err := a.answerReaction(t, a.master, &playv1.Encounter{Id: encounterID}, window, passAnswer); err != nil {
			t.Errorf("the master's tap: %v", err)
		}
	})
	hook := func() error { tap(); return nil }
	directory.hook.Store(&hook)
	elapse(a.h, 32*time.Second, first)
	sawChange(t, w) // forwarded once the look, with its try, is over
	a.wantTable(t, after, 0, 1, 0)
	if got := logged(); got != "" {
		t.Errorf("logged above DEBUG:\n%s", got)
	}
}

// An offer the master skips at 30 s is refused to the server's try that had read it: it stays skipped, with one line each.
// The try is made by hand, as a look reads the offers after the hook of the other tests.
func TestTheServersTryOfAnOfferTheMasterSkippedIsRefused(t *testing.T) {
	t.Parallel()
	a, _ := offersTable(t)
	g := &passGate{s: a.h.svc, campaignID: a.campaignID, since: a.h.svc.now()}
	waits := a.waitsOf(t)
	encounterID := a.get(t, a.master).GetId()
	after := a.lastSeq(t)
	a.h.clock.advance(30 * time.Second)
	a.passByHand(t)
	a.h.clock.advance(2 * time.Second)
	m := authz.Membership{CampaignID: a.campaignID, UserID: a.master.id, Role: authz.RoleMaster}
	for _, o := range waits {
		err := g.pass(logging.WithRequest(t.Context(), logging.NewRequestID(), ""), m, encounterID, o, o.GetOpenedAt().AsTime())
		if connect.CodeOf(err) != connect.CodeAborted {
			t.Errorf("the server's try after the master's: %v, want the offer gone", err)
		}
	}
	a.wantTable(t, after, 0, len(waits), 0)
}
