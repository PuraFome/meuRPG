package play

import (
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dbtest"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
)

// The server's own pass of a reaction (RN-31) against what can reach the server at the same moment: the player's answer, the
// master's undo and another instance's pass. The two are made to meet where the server has read the waits and has not passed
// yet, never by timing: one wins, the other is refused, and nothing is done twice. These tests need the database.

// The orders the two sides of a meeting come in.
const (
	otherFirst  = "the other call first"
	serverFirst = "the server's pass first"
	atOnce      = "both at once"
)

var orders = []string{otherFirst, serverFirst, atOnce}

// serverTry is one try of the server's pass. It calls read once it has read the wait and before it passes it.
type serverTry func(read func())

// meet runs the server's try and another call in one of the orders, and returns the other's error.
func meet(order string, try serverTry, other func() error) (err error) {
	switch order {
	case otherFirst:
		try(sync.OnceFunc(func() { err = other() }))
	case serverFirst:
		try(func() {})
		err = other()
	default:
		barrier := dbtest.NewBarrier(2)
		var wg sync.WaitGroup
		wg.Go(func() { try(sync.OnceFunc(barrier.Wait)) })
		wg.Go(func() {
			barrier.Wait()
			err = other()
		})
		wg.Wait()
	}
	return err
}

// bothTry runs the tries of two instances: at once, or the second one whole between the first one's read and its pass.
func bothTry(order string, first, second serverTry) {
	if order != atOnce {
		first(sync.OnceFunc(func() { second(func() {}) }))
		return
	}
	barrier := dbtest.NewBarrier(2)
	var wg sync.WaitGroup
	for _, try := range []serverTry{first, second} {
		wg.Go(func() { try(sync.OnceFunc(barrier.Wait)) })
	}
	wg.Wait()
}

// gateOf is the gate of a stream of h that starts to watch now.
func gateOf(h *harness, campaignID string) *passGate {
	return &passGate{s: h.svc, campaignID: campaignID, since: h.svc.now()}
}

// windowTry is a stream's look, stopped where it has read the windows.
func windowTry(t *testing.T, h *harness, campaignID string) serverTry {
	t.Helper()
	directory := hooked(h)
	g := gateOf(h, campaignID)
	return func(read func()) {
		hook := func() error { read(); return nil }
		directory.hook.Store(&hook)
		g.look(t.Context())
	}
}

// offerTry is the try of one offer that a look read before: the hook of the windows comes before a look reads the offers.
func (a *armed) offerTry(t *testing.T, h *harness, encounterID string, offer *playv1.ReactionWindow) serverTry {
	t.Helper()
	g := gateOf(h, a.campaignID)
	m := authz.Membership{CampaignID: a.campaignID, UserID: a.master.id, Role: authz.RoleMaster}
	return func(read func()) {
		ctx := logging.WithRequest(t.Context(), logging.NewRequestID(), "")
		read()
		g.report(ctx, g.pass(ctx, m, encounterID, offer, offer.GetOpenedAt().AsTime()))
	}
}

// oneWon checks that the other call or the server won, never both nor neither, that the loser was refused, and that in a fixed
// order the winner is the one that came first.
func oneWon(t *testing.T, order string, err error, server bool) {
	t.Helper()
	switch connect.CodeOf(err) {
	case connect.CodeFailedPrecondition, connect.CodeNotFound, connect.CodeAborted:
	default:
		if err != nil {
			t.Errorf("the other call: %v, want it done or refused", err)
		}
	}
	if (err == nil) == server {
		t.Errorf("the other call's error = %v and the server's pass won = %v, want exactly one of the two", err, server)
	}
	if order == otherFirst && server || order == serverFirst && !server {
		t.Errorf("the server's pass won = %v, want the one that came first", server)
	}
}

// passedAlone says whether a window is recorded as passed by itself, and fails on more than one.
func (a *armed) passedAlone(t *testing.T) bool {
	t.Helper()
	n := a.countOf(t, `SELECT count(*) FROM reaction_windows WHERE outcome->>'alone' = 'true'`)
	if n > 1 {
		t.Errorf("%d windows recorded as passed alone, want at most one", n)
	}
	return n == 1
}

// noLine checks that the meeting logged nothing: the loser's refusal is an ordinary one.
func noLine(t *testing.T, logged ...func() string) {
	t.Helper()
	for _, l := range logged {
		if got := l(); got != "" {
			t.Errorf("logged above DEBUG:\n%s", got)
		}
	}
}

// The player's "Usar" meets the server's pass of her window: one wins, and the use and the reaction are spent only if she won.
func TestAnAnswerMeetsTheServersPass(t *testing.T) {
	t.Parallel()
	for _, order := range orders {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			dbtest.PoolSize(t, 4)
			m := haloTable(t)
			e, w := m.haloWindow(t)
			logged := loudLog(m.h)
			after := m.lastSeq(t)
			try := windowTry(t, m.h, m.campaignID)
			m.h.clock.advance(32 * time.Second)
			err := meet(order, try, func() error {
				_, err := m.answerReaction(t, m.ana, e, w.GetId(), useAnswer(0))
				return err
			})
			oneWon(t, order, err, m.passedAlone(t))
			m.settled(t, e, err == nil)
			if n := m.countOf(t, `SELECT count(*) FROM session_events WHERE seq > $1`, after); n != 1 {
				t.Errorf("%d events, want the one of the answer or of the pass", n)
			}
			noLine(t, logged)
		})
	}
}

// The master's undo of the release that opened the window meets the server's pass of it: either the release is taken back, and
// no pass is written, or the window is passed, and the undo that named the release is refused.
func TestAnUndoMeetsTheServersPass(t *testing.T) {
	t.Parallel()
	for _, order := range orders {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			dbtest.PoolSize(t, 4)
			a, _ := readiedSpellTable(t)
			e := a.get(t, a.master)
			release := a.log(t, a.master, e).GetUndoableEventId()
			logged := loudLog(a.h)
			after := a.lastSeq(t)
			try := windowTry(t, a.h, a.campaignID)
			a.h.clock.advance(32 * time.Second)
			err := meet(order, try, func() error { return a.undo(t, a.master, e, release) })
			server := a.passedAlone(t)
			oneWon(t, order, err, server)
			lines, alone := 1, 0 // the undo's event, or the pass and the spell it released
			if server {
				lines, alone = 2, 1
			}
			a.wantTable(t, after, 0, lines, alone)
			noLine(t, logged)
		})
	}
}

// Two instances' passes of one window: one writes it, and the other is refused without a line.
func TestTwoInstancesPassesOfAWindowMeet(t *testing.T) {
	t.Parallel()
	for _, order := range []string{otherFirst, atOnce} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			dbtest.PoolSize(t, 4)
			a, _ := counterspellTable(t)
			other, _ := instance(t, a.h)
			logged, otherLogged := loudLog(a.h), loudLog(other)
			after := a.lastSeq(t)
			first, second := windowTry(t, a.h, a.campaignID), windowTry(t, other, a.campaignID)
			a.h.clock.advance(32 * time.Second)
			bothTry(order, first, second)
			if !a.passedAlone(t) {
				t.Error("no window passed alone")
			}
			a.wantTable(t, after, 0, 1, 1) // one pass
			noLine(t, logged, otherLogged)
		})
	}
}

// torenOffer is the fight of the offers with the one Toren has, as the master reads it, and the attack it takes.
func torenOffer(t *testing.T) (c *cave, encounterID string, offer *playv1.ReactionWindow, attack string) {
	t.Helper()
	c = offerCave(t)
	e := c.get(t, c.master)
	toren := c.id(t, "Toren")
	waits := c.waitsOf(t)
	i := slices.IndexFunc(waits, func(w *playv1.ReactionWindow) bool { return w.GetReactorId() == toren })
	offers := e.GetOpportunityOffers()
	j := slices.IndexFunc(offers, func(o *playv1.OpportunityOffer) bool { return o.GetReactorId() == toren })
	if i < 0 || j < 0 || len(offers[j].GetAttacks()) == 0 {
		t.Fatalf("Toren's offer: waits = %v, offers = %v", waits, offers)
	}
	return c, e.GetId(), waits[i], offers[j].GetAttacks()[0].GetKey()
}

// offerState is the state of the offer in the database.
func (a *armed) offerState(t *testing.T, id, want string) {
	t.Helper()
	if a.countOf(t, `SELECT count(*) FROM opportunity_offers WHERE id = $1 AND state = $2`, id, want) != 1 {
		t.Errorf("the offer is not %q", want)
	}
}

// The player's opportunity attack meets the server's pass of the offer: the reaction is spent once, only if he won.
func TestAnOpportunityAttackMeetsTheServersPass(t *testing.T) {
	t.Parallel()
	for _, order := range orders {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			dbtest.PoolSize(t, 4)
			c, encounterID, offer, attack := torenOffer(t)
			req := &playv1.RollAttackRequest{
				CampaignId: c.campaignID, EncounterId: encounterID, AttackerId: c.id(t, "Toren"), AttackKey: attack,
				TargetId: c.id(t, "Goblin 1"), IdempotencyKey: newKey(), OpportunityOfferId: offer.GetId(),
			}
			d20(2)(req)
			logged := loudLog(c.h)
			after := c.lastSeq(t)
			try := c.offerTry(t, c.h, encounterID, offer)
			c.h.clock.advance(32 * time.Second)
			err := meet(order, try, func() error {
				_, err := c.caio.combat.RollAttack(t.Context(), connect.NewRequest(req))
				return err
			})
			skipped := c.countOf(t, `SELECT count(*) FROM opportunity_offers WHERE id = $1 AND state = 'skipped'`, offer.GetId()) == 1
			oneWon(t, order, err, skipped)
			want := "attacked"
			if skipped {
				want = "skipped"
			}
			c.offerState(t, offer.GetId(), want)
			if got := byLabel(t, c.get(t, c.master), "Toren").GetReactionUsed(); got != (err == nil) {
				t.Errorf("Toren's reaction used = %v, want %v", got, err == nil)
			}
			if n := c.countOf(t, `SELECT count(*) FROM session_events WHERE seq > $1`, after); n != 1 {
				t.Errorf("%d events, want one", n)
			}
			noLine(t, logged)
		})
	}
}

// The master's undo of the walk that made the offers meets the server's pass of one.
func TestAnUndoMeetsTheServersPassOfAnOffer(t *testing.T) {
	t.Parallel()
	for _, order := range orders {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			dbtest.PoolSize(t, 4)
			c, encounterID, offer, _ := torenOffer(t)
			e := c.get(t, c.master)
			walk := c.log(t, c.master, e).GetUndoableEventId()
			offers := c.unpassed(t)
			logged := loudLog(c.h)
			after := c.lastSeq(t)
			try := c.offerTry(t, c.h, encounterID, offer)
			c.h.clock.advance(32 * time.Second)
			err := meet(order, try, func() error { return c.undo(t, c.master, e, walk) })
			skipped := c.countOf(t, `SELECT count(*) FROM opportunity_offers WHERE state = 'skipped'`) == 1
			oneWon(t, order, err, skipped)
			waiting := 0
			if skipped {
				waiting = offers - 1
				c.offerState(t, offer.GetId(), "skipped")
			}
			c.wantTable(t, after, waiting, 1, 0) // the pass's event, or the undo's
			noLine(t, logged)
		})
	}
}

// Two instances' passes of one offer: one writes it, and the other is refused without a line.
func TestTwoInstancesPassesOfAnOfferMeet(t *testing.T) {
	t.Parallel()
	for _, order := range []string{otherFirst, atOnce} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			dbtest.PoolSize(t, 4)
			c, encounterID, offer, _ := torenOffer(t)
			other, _ := instance(t, c.h)
			offers := c.unpassed(t)
			logged, otherLogged := loudLog(c.h), loudLog(other)
			after := c.lastSeq(t)
			first, second := c.offerTry(t, c.h, encounterID, offer), c.offerTry(t, other, encounterID, offer)
			c.h.clock.advance(32 * time.Second)
			bothTry(order, first, second)
			c.offerState(t, offer.GetId(), "skipped")
			c.wantTable(t, after, offers-1, 1, 0)
			noLine(t, logged, otherLogged)
		})
	}
}
