package play

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/play/autopass"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The server passes a reaction nobody answers (RN-31): every stream of the session keeps its own timer of the waits, and what is
// over goes down the road of the master's "Deixar passar", as the master, judged again inside its transaction.

// passPlan is the server's own work on the waits: since when the stream watches and, for a pass, the window or offer and the start
// of the wait the stream read.
type passPlan struct {
	id           string
	start, since time.Time
}

type passPlanKey struct{}

// passOf is the plan the context carries, nil for a call of a person.
func passOf(ctx context.Context) *passPlan {
	p, _ := ctx.Value(passPlanKey{}).(*passPlan)
	return p
}

// judge says the change is the server's own pass of the window or offer id, whose row was read under the session's lock, and
// refuses it when that wait is not the one the stream read, is not over, or the window was answered meanwhile and asks its second
// question (second). The road itself refuses the rest (turn, hold, status).
func (c *combatTx) judge(id string, start time.Time, second bool, t windowTrigger) (bool, error) {
	if c.pass == nil || c.pass.id != id {
		return false, nil
	}
	if second || !start.Equal(c.pass.start) || c.now.Before(autopass.Due(start, t.WaitBegan, t.HeldAt, c.pass.since)) {
		return false, errNotYourTurnToAnswer()
	}
	return true, nil
}

// passGate is one stream's own timer of the waits that pass by themselves.
type passGate struct {
	s          *Service
	campaignID string
	since      time.Time
	seq        int64 // the session's hint number at the last look
	// retry: the next heartbeat looks whatever the number says. failed: the stream has written its ERROR line.
	retry, failed bool
	due           <-chan time.Time // nil while nothing is to come
}

// watchPasses starts the timer of a stream that has just connected, with its first look.
func (s *Service) watchPasses(ctx context.Context, campaignID string, session playdb.GameSession) *passGate {
	g := &passGate{s: s, campaignID: campaignID, since: s.now(), seq: session.HintSeq}
	g.look(ctx)
	return g
}

// heard looks when the hint number moved since the last look; a heartbeat (beat) also after a look that left something to try
// again. 0 is no number.
func (g *passGate) heard(ctx context.Context, seq int64, beat bool) {
	if seq > g.seq || beat && g.retry {
		g.seq = max(seq, g.seq)
		g.look(ctx)
	}
}

// look passes what is over, once each, and sets the timer to the soonest wait still to come. It does not run on the stream's
// context, so a page that closes does not cut a pass in half, and its log fields are not the stream's user's.
func (g *passGate) look(ctx context.Context) {
	ctx, cancel := context.WithTimeout(logging.WithRequest(context.WithoutCancel(ctx), logging.NewRequestID(), ""), publishTimeout)
	defer cancel()
	logging.SetCampaignID(ctx, g.campaignID)
	ctx = context.WithValue(ctx, passPlanKey{}, &passPlan{since: g.since}) // its failures are report's line alone
	g.due, g.retry = nil, false
	g.report(ctx, g.passOver(ctx))
}

// passOver is look's work: it reads the windows and offers as the master does, so that the start of a wait is the screens' own.
func (g *passGate) passOver(ctx context.Context) error {
	enc, err := g.s.openEncounterOf(ctx, g.campaignID)
	if enc == nil {
		return err
	}
	d, err := loadEncounter(ctx, g.s.queries, *enc, g.s.d20Rerolls)
	if err != nil {
		return err
	}
	masterID, err := g.s.campaigns.MasterID(ctx, g.campaignID)
	if err != nil {
		return fmt.Errorf("find the campaign's master: %w", err)
	}
	logging.SetUserID(ctx, masterID)
	m := authz.Membership{CampaignID: g.campaignID, UserID: masterID, Role: authz.RoleMaster}
	windows, _, err := g.s.reactionView(ctx, m, d, viewerOf(m), g.s.namesFor(ctx, g.campaignID))
	if err != nil {
		return err
	}
	var soonest time.Time
	for _, w := range windows {
		if w.GetOpenedAt() == nil {
			continue
		}
		var t windowTrigger // the mark and the hold, which an offer does not have
		if i := slices.IndexFunc(d.openWindows, func(row playdb.ReactionWindow) bool { return row.ID == w.GetId() }); i >= 0 {
			t = windowTriggerOf(d.openWindows[i])
		}
		start := w.GetOpenedAt().AsTime()
		switch due := autopass.Due(start, t.WaitBegan, t.HeldAt, g.since); {
		case !due.After(g.s.now()):
			g.retry = true
			g.report(ctx, g.pass(ctx, m, d.enc.ID, w, start))
		case soonest.IsZero() || due.Before(soonest):
			soonest = due
		}
	}
	if !soonest.IsZero() {
		g.due = g.s.live.PassAfter(soonest.Sub(g.s.now()))
	}
	return nil
}

// pass passes a wait as the master, down the road of "Deixar passar" (SkipOpportunity's for an offer).
func (g *passGate) pass(ctx context.Context, m authz.Membership, encounterID string, w *playv1.ReactionWindow, start time.Time) error {
	ctx = context.WithValue(ctx, passPlanKey{}, &passPlan{id: w.GetId(), start: start, since: g.since})
	key := uuid.NewString()
	if w.GetKind() == playv1.ReactionKind_REACTION_KIND_OPPORTUNITY {
		_, err := g.s.answerOffer(ctx, m, encounterID, w.GetId(), key, offerSkipped)
		return err
	}
	msg := &playv1.AnswerReactionRequest{CampaignId: g.campaignID, EncounterId: encounterID, WindowId: w.GetId(), IdempotencyKey: key, Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS}
	_, err := g.s.answerOpenWindow(ctx, m, answerInput{key: key, encID: encounterID, winID: w.GetId(), choice: msg.GetAnswer()}, msg)
	return err
}

// report keeps a failure for the next heartbeat and writes its line: the stream's first is an ERROR, the next ones are WARN. An
// ordinary refusal (answered, undone, marked, passed by another stream) is no failure, and nil is none.
func (g *passGate) report(ctx context.Context, err error) {
	switch code := connect.CodeOf(err); {
	case err == nil, code == connect.CodeFailedPrecondition, code == connect.CodeNotFound, code == connect.CodeAborted:
		return
	}
	level := slog.LevelError
	if g.failed {
		level = slog.LevelWarn
	}
	g.failed, g.retry = true, true
	g.s.logger.Log(ctx, level, "play: cannot pass a reaction by itself", "error", err)
}
