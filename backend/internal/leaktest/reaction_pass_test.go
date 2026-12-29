package leaktest

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The server's own pass of a reaction (RN-31) tells the players and the table screen nothing that the master's own "Deixar
// passar" does not (RN-10): two worlds built alike are read before, during and after the wait, one passed by each, and the
// reads and the streams of a second player, of the reactor and of the table screen are compared.

// passWorld is a world with something that waits: its combat and the master's own "Deixar passar" of it.
type passWorld func(t *testing.T) (w *world, encounterID string, byHand func())

// plainWindow is the window of Toren's feature, for a goblin in view.
func plainWindow(t *testing.T) (*world, string, func()) {
	t.Helper()
	w, window := featureAskedOfCaio(t, false)
	return w, w.encounter.GetId(), func() {
		must(w.master.combat.AnswerReaction(t.Context(), rq(&playv1.AnswerReactionRequest{
			CampaignId: w.campaign, EncounterId: w.encounter.GetId(), WindowId: window, Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS, IdempotencyKey: newKey(),
		})))
	}
}

// offerOfAnUnseenMover is Toren's opportunity attack on the skeleton, which the master hid after it walked: Ana does not see it.
func offerOfAnUnseenMover(t *testing.T) (*world, string, func()) {
	t.Helper()
	rt := skeletonProvokes(t)
	rt.hide(t, "Esqueleto")
	if rt.combatantOf(rt.ana, "Esqueleto") != nil {
		t.Fatal("Ana sees the mover")
	}
	offers := rt.encounterOf(rt.master).GetOpportunityOffers()
	if len(offers) != 1 {
		t.Fatalf("the offers = %v, want Toren's", offers)
	}
	return rt.world, rt.encounter.GetId(), func() {
		must(rt.master.combat.SkipOpportunity(t.Context(), rq(&playv1.SkipOpportunityRequest{
			CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), OpportunityOfferId: offers[0].GetId(), IdempotencyKey: newKey(),
		})))
	}
}

// tableReads is what the reactor, a second player and the table screen read of the combat, ids and times made alike.
func (w *world) tableReads(t *testing.T, encounterID string) map[string]string {
	t.Helper()
	out := map[string]string{}
	alike := func(body []byte) string { return revisions.ReplaceAllString(normalizeRead(string(body)), `"$1":0`) }
	for name, p := range map[string]*person{"the reactor": w.caio, "the second player": w.ana} {
		for what, procedure := range map[string]string{
			"combat": playv1connect.CombatServiceGetEncounterProcedure, "log": playv1connect.CombatServiceListCombatLogProcedure,
		} {
			var r reply
			if what == "combat" {
				r = p.call(procedure, &playv1.GetEncounterRequest{CampaignId: w.campaign})
			} else {
				r = p.call(procedure, &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: encounterID})
			}
			out[name+"'s "+what] = alike(r.body)
		}
	}
	screen := must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))
	body, err := protojson.Marshal(screen)
	if err != nil {
		t.Fatalf("marshal the table screen: %v", err)
	}
	out["the table screen"] = alike(body)
	return out
}

// heard is the events a stream received after its first n, heartbeats apart, ids and times made alike.
func heard(t *testing.T, sw *streamWatcher, n int) string {
	t.Helper()
	var out []string
	for _, ev := range sw.since(n) {
		if ev.GetHeartbeat() != nil {
			continue
		}
		body, err := protojson.Marshal(ev)
		if err != nil {
			t.Fatalf("marshal an event: %v", err)
		}
		out = append(out, revisions.ReplaceAllString(string(body), `"$1":0`))
	}
	slices.Sort(out) // the hints of one change have no order among themselves
	return normalizeRead(strings.Join(out, "\n"))
}

// beat waits for two heartbeats of each stream: a stream that beats has made its first look. What was published before the first
// of them is expected to be sent by the second, not certain: the loop has no order between an event and the heartbeat's ticker.
func beat(t *testing.T, streams ...*streamWatcher) {
	t.Helper()
	for _, sw := range streams {
		n := sw.count()
		for range 2 {
			sw.beatAfter(t, n, func(int64) bool { return true })
			n = sw.count()
		}
	}
}

// closedFor waits for the stream to hear that the combat changed, after its first n events.
func closedFor(t *testing.T, sw *streamWatcher, n int) {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for !slices.ContainsFunc(sw.since(n), func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetEncounterChanged() != nil }) {
		select {
		case <-sw.more:
		case <-deadline:
			t.Fatalf("%s's stream never heard of the pass", sw.p.name)
		}
	}
}

// nextTimer is the next timer a stream starts, which must be of about the wait want.
func nextTimer(t *testing.T, timers <-chan passTimer, want time.Duration) passTimer {
	t.Helper()
	select {
	case timer := <-timers:
		if (timer.wait - want).Abs() > 50*time.Millisecond {
			t.Errorf("the stream waits %v, want %v", timer.wait, want)
		}
		return timer
	case <-time.After(20 * time.Second):
		t.Fatal("no stream started a wait for a reaction")
		return passTimer{}
	}
}

// changedScreen waits for the table screen's stream to hear that it changed: it says so a moment after the streams of the fight.
func changedScreen(t *testing.T, tv *tvWatcher) {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for tv.count("changed") == 0 {
		select {
		case <-tv.more:
		case <-deadline:
			t.Fatal("the table screen never heard of the pass")
		}
	}
}

// runPass reads a world before its wait ends, a second before the server's pass and after the pass, made by the server from the
// master's stream or by the master's own tap at the same moment.
func runPass(t *testing.T, build passWorld, byServer bool) map[string]string {
	t.Helper()
	w, encounterID, byHand := build(t)
	watchers := map[string]*streamWatcher{"the reactor": w.watchStream(w.caio), "the second player": w.watchStream(w.ana)}
	tv := w.watchTV(w.master)
	beat(t, watchers["the reactor"], watchers["the second player"]) // their looks are over before the timers are taken
	var timers <-chan passTimer
	if byServer {
		timers = w.takePassTimers()
	}
	passer := w.watchStream(w.master)
	from := map[string]int{}
	for name, sw := range watchers {
		from[name] = sw.count()
	}
	out := map[string]string{}
	read := func(when string) {
		for what, got := range w.tableReads(t, encounterID) {
			out[when+": "+what] = got
		}
	}
	read("before")
	var second passTimer
	if byServer {
		first := nextTimer(t, timers, 32*time.Second)
		w.clock.advance(31 * time.Second)
		first.fire <- time.Time{}
		second = nextTimer(t, timers, time.Second)
	} else {
		w.clock.advance(31 * time.Second)
	}
	read("during")
	w.clock.advance(time.Second)
	n := passer.count()
	if byServer {
		second.fire <- time.Time{}
	} else {
		byHand()
	}
	closedFor(t, passer, n)
	if left := w.waitsLeft(t); left != 0 {
		t.Errorf("%d wait(s) left after the pass", left)
	}
	w.hints.Settle(t)
	beat(t, watchers["the reactor"], watchers["the second player"])
	read("after")
	out["counters"] = fmt.Sprint(w.counters(t))
	for name, sw := range watchers {
		out["heard by "+name] = heard(t, sw, from[name])
	}
	changedScreen(t, tv)
	screen := map[string]int{}
	tv.mu.Lock()
	for _, ev := range tv.events {
		screen[tvEventCase(ev)]++
	}
	tv.mu.Unlock()
	delete(screen, "heartbeat")
	out["heard by the table screen"] = strings.Join(slices.Sorted(maps.Keys(screen)), " ")
	return out
}

// waitsLeft is how many windows are open and offers pending in the database.
func (w *world) waitsLeft(t *testing.T) (n int) {
	t.Helper()
	const sql = `SELECT (SELECT count(*) FROM reaction_windows WHERE status = 'open') + (SELECT count(*) FROM opportunity_offers WHERE state = 'pending')`
	if err := w.pool.QueryRow(t.Context(), sql).Scan(&n); err != nil {
		t.Fatalf("count the waits: %v", err)
	}
	return n
}

// passedAloneField is the record that a window passed by itself, in the event that says it closed.
var passedAloneField = regexp.MustCompile(`,\s*"passedAlone":\s*true`)

// sameAsByHand runs the world both ways and fails on anything the others read or hear differently. The one difference allowed
// is the record that the window passed by itself, in what each of recorded reads, who may read it.
func sameAsByHand(t *testing.T, build passWorld, recorded ...string) {
	t.Helper()
	byHand, byServer := runPass(t, build, false), runPass(t, build, true)
	for _, what := range recorded {
		if !passedAloneField.MatchString(byServer[what]) || passedAloneField.MatchString(byHand[what]) {
			t.Errorf("%s: want the record that it passed by itself after the server's pass alone\nserver's %s\nmaster's %s", what, byServer[what], byHand[what])
		}
		byServer[what] = passedAloneField.ReplaceAllString(byServer[what], "")
	}
	for _, what := range slices.Sorted(maps.Keys(byHand)) {
		if byServer[what] != byHand[what] {
			t.Errorf("%s: with the server's pass %s\nwith the master's %s", what, byServer[what], byHand[what])
		}
	}
}

// A window in view and an offer whose mover a player does not see read the same whether the server passed them or the master did.
func TestTheServersPassReadsAsTheMastersToTheTable(t *testing.T) {
	t.Run("a plain window", func(t *testing.T) { sameAsByHand(t, plainWindow, "heard by the reactor") })
	t.Run("an offer of an unseen mover", func(t *testing.T) { sameAsByHand(t, offerOfAnUnseenMover) })
}

// A hidden creature's window never passes by itself: with the master's stream there for an hour, no wait is started, the window
// stays and the others read and hear what they did when it opened.
func TestAHiddenCreaturesWindowNeverPassesByItself(t *testing.T) {
	w, _ := featureAskedOfCaio(t, true)
	reactor, second := w.watchStream(w.caio), w.watchStream(w.ana)
	beat(t, reactor, second)
	timers := w.takePassTimers()
	passer := w.watchStream(w.master)
	beat(t, passer)
	before := w.tableReads(t, w.encounter.GetId())
	from := map[*streamWatcher]int{reactor: reactor.count(), second: second.count(), passer: passer.count()}
	w.clock.advance(time.Hour)
	beat(t, reactor, second, passer)
	after := w.tableReads(t, w.encounter.GetId())
	w.readScreen(t, "an hour into a hidden creature's window", w.tvReader(), nil)
	if len(timers) != 0 || w.waitsLeft(t) != 1 {
		t.Errorf("%d wait(s) started and %d left, want none started and the window left", len(timers), w.waitsLeft(t))
	}
	if !maps.Equal(before, after) {
		t.Errorf("an hour later the table reads\n%v\nwant\n%v", after, before)
	}
	for sw, n := range from {
		if got := heard(t, sw, n); got != "" {
			t.Errorf("%s heard %s", sw.p.name, got)
		}
	}
}

// readiedForToren is a fight with the window of Toren's readied spell open.
func readiedForToren(t *testing.T) (*world, string) {
	t.Helper()
	w := newWorld(t)
	w.onTorenTurnAsWizard()
	toren := w.combatant(w.toren)
	readied := must(w.caio.ready.ReadyAction(t.Context(), rq(&playv1.ReadyActionRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: toren.GetId(), IdempotencyKey: newKey(),
		TriggerText: w.secrets.marker("readied-spell-held-wait-trigger", w.caio), Kind: playv1.ReadiedKind_READIED_KIND_SPELL, SpellKey: "spell:hold-person", SlotLevel: 2,
	}))).GetEncounter()
	row := w.combatantOf(readied, w.toren.GetId()).GetReadied().GetId()
	w.endTurnOf(toren)
	must(w.master.ready.FireReadied(t.Context(), rq(&playv1.FireReadiedRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), ReadiedId: row, IdempotencyKey: newKey()})))
	window := windowOfKind(w.master, w, playv1.ReactionKind_REACTION_KIND_READIED)
	if window == nil {
		t.Fatal("no window of the readied spell")
	}
	return w, window.GetId()
}

// counters are the session's events, the combat's revision and the session's hint number.
func (w *world) counters(t *testing.T) (got [3]int64) {
	t.Helper()
	const sql = `SELECT (SELECT count(*) FROM session_events), (SELECT max(revision) FROM encounters), (SELECT max(hint_seq) FROM game_sessions)`
	if err := w.pool.QueryRow(t.Context(), sql).Scan(&got[0], &got[1], &got[2]); err != nil {
		t.Fatalf("read the counters: %v", err)
	}
	return got
}

// heldAt is the moment the window's wait was last held, empty for none.
func (w *world) heldAt(t *testing.T, window string) (at string) {
	t.Helper()
	if err := w.pool.QueryRow(t.Context(), `SELECT coalesce(trigger->>'held_at', '') FROM reaction_windows WHERE id = $1`, window).Scan(&at); err != nil {
		t.Fatalf("read the held moment: %v", err)
	}
	return at
}

// heardNothing fails on anything but a heartbeat that a stream received after its first from events.
func heardNothing(t *testing.T, streams []*streamWatcher, from []int) {
	t.Helper()
	for i, sw := range streams {
		if got := heard(t, sw, from[i]); got != "" {
			t.Errorf("%s heard %s", sw.p.name, got)
		}
	}
}

// waitTimes are the fields that say how long a wait has run, which the clock moves on its own.
var waitTimes = regexp.MustCompile(`"(openMs|waitedMs)":\s*"?\d+"?`)

// The master's repeated call for an open step of a readied window holds the server's pass and tells nobody anything: no event,
// no revision, no hint, and every read as before.
func TestTheMastersRepeatedCallOnAReadiedWindowTellsNobody(t *testing.T) {
	w, window := readiedForToren(t)
	call := func() {
		t.Helper()
		if r := w.markRolling(w.master, window, false); !r.ok() {
			t.Fatalf("the master's call = %d %s", r.status, r.body)
		}
	}
	call() // the first call begins the wait, which is told
	streams := []*streamWatcher{w.watchStream(w.master), w.watchStream(w.ana), w.watchStream(w.caio)}
	tv := w.watchTV(w.master)
	w.hints.Settle(t)
	beat(t, streams...)
	w.clock.advance(100 * time.Second)
	read := func() map[string]string {
		out := w.tableReads(t, w.encounter.GetId())
		for what, got := range out {
			out[what] = waitTimes.ReplaceAllString(got, `"$1":0`)
		}
		return out
	}
	before, written, moment := read(), w.counters(t), w.heldAt(t, window)
	var from []int
	for _, sw := range streams {
		from = append(from, sw.count())
	}
	screen := tv.count("changed")
	for range 3 {
		call()
	}
	w.hints.Settle(t)
	beat(t, streams...)
	if w.heldAt(t, window) == moment {
		t.Error("the repeated call did not move the held moment") // the positive control
	}
	if got := w.counters(t); got != written {
		t.Errorf("events, revision and hint number = %v, want %v", got, written)
	}
	if after := read(); !maps.Equal(before, after) {
		t.Errorf("after the repeated calls the table reads\n%v\nwant\n%v", after, before)
	}
	heardNothing(t, streams, from)
	if got := tv.count("changed"); got != screen {
		t.Errorf("the table screen heard %d changes, want %d", got, screen)
	}
}
