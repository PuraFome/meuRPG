package play

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/play/autopass"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// The server passes a reaction nobody answers (RN-31): every stream of the session keeps its own timer of the waits, and what is
// over goes down the road of the master's "Deixar passar", as the master, judged again inside its transaction.

// passPlan is the server's own pass: the window or offer, the start of the wait the stream read and since when the stream watches.
type passPlan struct {
	id           string
	start, since time.Time
}

type passPlanKey struct{}

// passOf is the pass the context carries, nil for a call of a person.
func passOf(ctx context.Context) *passPlan {
	p, _ := ctx.Value(passPlanKey{}).(*passPlan)
	return p
}

// turnNow says the window's turn to be answered has come: it is the first of its group (answerNow) and, for a readied action, its
// attack is not held for other windows.
func turnNow(ctx context.Context, q *playdb.Queries, encounterID string, w playdb.ReactionWindow, answerNow bool) (bool, error) {
	if reaction.Kind(w.Kind) != reaction.Readied || !answerNow {
		return answerNow, nil
	}
	held, err := readiedHeld(ctx, q, encounterID, w.ID)
	return !held, err
}

// windowStart is when the wait of an open window that passes by itself began, nil for one that does not. The screens' count and
// the server's pass both read it here; player says the reactor is a player's character.
func windowStart(w playdb.ReactionWindow, player, turn bool) *time.Time {
	t := windowTriggerOf(w)
	return autopass.Facts{Kind: reaction.Kind(w.Kind), Turn: turn, Player: player, SecondStep: w.Step == stepSecond, Hidden: t.Hidden, Quiet: t.Quiet}.Opened(w.CreatedAt)
}

// offerStart is windowStart for an opportunity offer: it starts when it was made, or put back (answered_at), and has none while
// its attack is held. A player's creature passes too.
func offerStart(ctx context.Context, q *playdb.Queries, encounterID string, o playdb.OpportunityOffer, reactor playdb.Combatant) *time.Time {
	turn := mustOfferNotBeHeld(ctx, q, encounterID, "", o.ID) == nil
	return autopass.Facts{Kind: autopass.Opportunity, Turn: turn, Player: reactor.Kind != kindNPC}.Opened(*cmp.Or(o.AnsweredAt, &o.CreatedAt))
}

// judgeWindow judges the server's own pass of w again, after its row is read under the session's lock; true says w closes by it.
func (c *combatTx) judgeWindow(ctx context.Context, w playdb.ReactionWindow, status string) (bool, error) {
	if c.pass == nil || c.pass.id != w.ID || status != windowAnswered {
		return false, nil
	}
	turn, err := turnNow(ctx, c.q, c.enc.ID, w, true)
	if err != nil {
		return false, err
	}
	t := windowTriggerOf(w)
	return true, c.judge(windowStart(w, true, turn), t.WaitBegan, t.HeldAt)
}

// judgeOffer is judgeWindow for an offer.
func (c *combatTx) judgeOffer(o playdb.OpportunityOffer) error {
	if c.pass == nil || c.pass.id != o.ID {
		return nil
	}
	return c.judge(cmp.Or(o.AnsweredAt, &o.CreatedAt), nil, nil)
}

// judge refuses a pass of a wait that is not the one the stream read, or is not over.
func (c *combatTx) judge(start, marked, held *time.Time) error {
	if start == nil || !start.Equal(c.pass.start) || c.now.Before(autopass.PassDue(*start, marked, held, c.pass.since)) {
		return errNotYourTurnToAnswer()
	}
	return nil
}

// passGate is one stream's own timer of the waits that pass by themselves.
type passGate struct {
	s                     *Service
	campaignID, sessionID string
	since                 time.Time
	seq                   int64 // the session's hint number at the last look
	// retry: the next heartbeat looks whatever the number says. failed: the stream has written its ERROR line.
	retry, failed bool
	due           <-chan time.Time // nil while nothing is to come
}

// pendingWait is a window or an offer that passes by itself, and when.
type pendingWait struct {
	encounterID, id string
	offer           bool
	start, due      time.Time
}

// watchPasses starts the timer of a stream that has just connected, with its first look.
func (s *Service) watchPasses(ctx context.Context, campaignID string, session playdb.GameSession) *passGate {
	g := &passGate{s: s, campaignID: campaignID, sessionID: session.ID, since: s.now(), seq: session.HintSeq}
	g.look(ctx)
	return g
}

// heard looks after an event that moved the session's hint number.
func (g *passGate) heard(ctx context.Context, seq int64) {
	if seq > g.seq {
		g.seq = seq
		g.look(ctx)
	}
}

// beat looks at a heartbeat whose number moved, or after a look that left something to try again; 0 is a number not read.
func (g *passGate) beat(ctx context.Context, seq int64) {
	if moved := seq != 0 && seq != g.seq; moved || g.retry {
		g.seq = cmp.Or(seq, g.seq)
		g.look(ctx)
	}
}

// look reads what waits, passes what is over, reads again and sets the timer to the soonest wait still to come. It does not run
// on the stream's context, so a page that closes does not cut a pass in half, and its log fields are not the stream's user's.
func (g *passGate) look(ctx context.Context) {
	ctx, cancel := context.WithTimeout(logging.WithRequest(context.WithoutCancel(ctx), logging.NewRequestID(), ""), publishTimeout)
	defer cancel()
	logging.SetCampaignID(ctx, g.campaignID)
	g.due, g.retry = nil, false
	waits, err := g.waits(ctx)
	if err == nil && g.passOver(ctx, waits) {
		waits, err = g.waits(ctx)
	}
	if err != nil {
		g.report(ctx, err)
		return
	}
	g.arm(waits)
}

// waits reads the windows and offers of the combat that pass by themselves, windows in their order and then offers.
func (g *passGate) waits(ctx context.Context) ([]pendingWait, error) {
	q := g.s.queries
	enc, err := q.GetOpenEncounter(ctx, g.sessionID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && enc.Status != statusActive) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the open encounter: %w", err)
	}
	open, errWindows := q.ListOpenReactionWindows(ctx, enc.ID)
	offers, errOffers := q.ListPendingOpportunityOffers(ctx, enc.ID)
	cs, errCombatants := q.ListCombatants(ctx, enc.ID)
	if err := errors.Join(errWindows, errOffers, errCombatants); err != nil {
		return nil, fmt.Errorf("read what waits: %w", err)
	}
	var out []pendingWait
	add := func(id string, offer bool, start, marked, held *time.Time) {
		if start != nil {
			out = append(out, pendingWait{encounterID: enc.ID, id: id, offer: offer, start: *start, due: autopass.PassDue(*start, marked, held, g.since)})
		}
	}
	byID, order := combatantsByID(cs), windowOrder(open)
	for _, w := range open {
		turn, err := turnNow(ctx, q, enc.ID, w, reaction.AnswerNow(order, w.ID))
		if err != nil {
			return nil, fmt.Errorf("read what holds a window: %w", err)
		}
		t := windowTriggerOf(w)
		add(w.ID, false, windowStart(w, byID[conv.OrZero(w.ReactorID)].Kind == kindPlayer, turn), t.WaitBegan, t.HeldAt)
	}
	for _, o := range offers {
		if reactor, ok := byID[o.ReactorID]; ok {
			add(o.ID, true, offerStart(ctx, q, enc.ID, o, reactor), nil, nil)
		}
	}
	return out, nil
}

// passOver tries each wait that is over, once, and says whether there was one.
func (g *passGate) passOver(ctx context.Context, waits []pendingWait) (tried bool) {
	for _, w := range waits {
		if w.due.After(g.s.now()) {
			continue
		}
		tried = true
		if err := g.pass(ctx, w); err != nil {
			g.report(ctx, err)
		}
	}
	return tried
}

// pass passes a wait as the campaign's master, down the road of "Deixar passar" (SkipOpportunity's for an offer).
func (g *passGate) pass(ctx context.Context, w pendingWait) error {
	masterID, err := g.s.campaigns.MasterID(ctx, g.campaignID)
	if err != nil {
		return fmt.Errorf("find the campaign's master: %w", err)
	}
	logging.SetUserID(ctx, masterID)
	m := authz.Membership{CampaignID: g.campaignID, UserID: masterID, Role: authz.RoleMaster}
	ctx = context.WithValue(ctx, passPlanKey{}, &passPlan{id: w.id, start: w.start, since: g.since})
	key := uuid.NewString()
	if w.offer {
		_, err = g.s.answerOffer(ctx, m, w.encounterID, w.id, key, offerSkipped)
		return err
	}
	msg := &playv1.AnswerReactionRequest{CampaignId: g.campaignID, EncounterId: w.encounterID, WindowId: w.id, IdempotencyKey: key, Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS}
	_, err = g.s.answerOpenWindow(ctx, m, answerInput{key: key, encID: w.encounterID, winID: w.id, choice: msg.GetAnswer()}, msg)
	return err
}

// report keeps a failure for the next heartbeat and writes its line: the stream's first is an ERROR, the next ones are WARN. An
// ordinary refusal (answered, undone, marked, passed by another stream) is no failure.
func (g *passGate) report(ctx context.Context, err error) {
	switch connect.CodeOf(err) {
	case connect.CodeFailedPrecondition, connect.CodeNotFound, connect.CodeAborted:
		return
	}
	level := slog.LevelError
	if g.failed {
		level = slog.LevelWarn
	}
	g.failed, g.retry = true, true
	g.s.logger.Log(ctx, level, "play: cannot pass a reaction by itself", "error", err)
}

// arm sets the timer to the soonest wait to come. One still over after its try is left to the next heartbeat.
func (g *passGate) arm(waits []pendingWait) {
	now := g.s.now()
	var soonest time.Time
	for _, w := range waits {
		switch {
		case !w.due.After(now):
			g.retry = true
		case soonest.IsZero() || w.due.Before(soonest):
			soonest = w.due
		}
	}
	if !soonest.IsZero() {
		g.due = g.s.live.PassAfter(soonest.Sub(now))
	}
}
