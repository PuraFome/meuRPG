package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/sessiontell"
	"github.com/PuraFome/meuRPG/backend/internal/play/castrow"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seam"
)

// sayFn is what an after-commit step of Service.tx sends through (hints.after): it stamps the event with the session's number.
type sayFn = seam.SayFn

// sayNow sends without a number, for the callers that tell the streams outside Service.tx (the calls of other modules after
// their own commit).
func (s *Service) sayNow(campaignID string, ev live.Event) { s.send(campaignID, ev) }

// sayWith is the say that stamps each event with seq (WatchGameSessionResponse.session_seq) and sends it; seq 0 sends it unstamped.
// It stamps a copy and never the caller's message: a publisher may send one message to several audiences, and a stream may be
// marshaling an earlier send of it.
func (s *Service) sayWith(seq int64) sayFn {
	return func(campaignID string, ev live.Event) {
		if seq > 0 && ev.Message != nil {
			ev.Message = proto.CloneOf(ev.Message)
			ev.Message.SessionSeq = seq
		}
		s.send(campaignID, ev)
	}
}

type sayKey struct{}

// withSay returns ctx carrying say, for the publishers of a combat handler's publish callback: they take only a context, and
// sayOf hands them the say that stamps with the number of the write.
func withSay(ctx context.Context, say sayFn) context.Context {
	return context.WithValue(ctx, sayKey{}, say)
}

// sayOf is the say a publisher called with ctx sends through: the one withSay put there, else sayNow (no number).
func (s *Service) sayOf(ctx context.Context) sayFn {
	if say, ok := ctx.Value(sayKey{}).(sayFn); ok {
		return say
	}
	return s.sayNow
}

// txOpen is Service.tx on the campaign's open session: the session is read first, with no lock, so tx can take its row lock as the
// first statement of the attempt, and fn is given it after the check that it is still the open one (stillOpen). It refuses with
// NO_OPEN_SESSION when the campaign has none.
func (s *Service) txOpen(ctx context.Context, campaignID string, fn func(tx pgx.Tx, h *hints, session playdb.GameSession) error) error {
	return s.txOpenOr(ctx, campaignID, errNoOpenSession, fn)
}

// txOpenOr is txOpen for a call that refuses a campaign with no open session with its own error (the puzzles' own reason).
func (s *Service) txOpenOr(ctx context.Context, campaignID string, none func() error, fn func(tx pgx.Tx, h *hints, session playdb.GameSession) error) error {
	open, err := s.queries.GetOpenGameSession(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none()
	}
	if err != nil {
		return fmt.Errorf("find the open session: %w", err)
	}
	if s.afterSessionRead != nil {
		s.afterSessionRead(campaignID) // a test changes the session here
	}
	return s.tx(ctx, open.ID, func(tx pgx.Tx, h *hints) error {
		session, err := stillOpenOr(ctx, s.queries.WithTx(tx), campaignID, open.ID, none)
		if err != nil {
			return err
		}
		return fn(tx, h, session)
	})
}

// txOrNone is the write of a call that needs no session but moves the screens of one that is open: onOpenSession, or, when the
// campaign has none, fn in a plain transaction whose hints are dropped (sessionID is "" then). A session that opens between the
// unlocked read and the commit is not locked by that write, and its screens read the change at their next Ready or read.
func (s *Service) txOrNone(ctx context.Context, campaignID string, fn func(tx pgx.Tx, h *hints, sessionID string) error) error {
	open, err := s.onOpenSession(ctx, campaignID, fn)
	if err != nil || open {
		return err
	}
	return s.inNoSession(ctx, campaignID, func(tx pgx.Tx, _ sessiontell.Tell) error { return fn(tx, &hints{}, "") })
}

// errSessionMoved says the open session is not the one read with no lock: it ended, or another opened.
var errSessionMoved = errors.New("the open session changed")

// maxSessionTries bounds how many times a write starts over because the session moved under the lock.
const maxSessionTries = 3

// onOpenSession is Service.tx on the campaign's open session for a write that also works without one. The session is read with no
// lock and checked under it: one that moved in between makes the write start over on the one open then. open is false, and nothing
// that fn did stands, when the campaign has none.
func (s *Service) onOpenSession(ctx context.Context, campaignID string, fn func(tx pgx.Tx, h *hints, sessionID string) error) (open bool, err error) {
	for try := 1; ; try++ {
		session, err := s.queries.GetOpenGameSession(ctx, campaignID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("find the open session: %w", err)
		}
		if s.afterSessionRead != nil {
			s.afterSessionRead(campaignID) // a test changes the session here
		}
		err = s.tx(ctx, session.ID, func(tx pgx.Tx, h *hints) error {
			if _, err := stillOpen(ctx, s.queries.WithTx(tx), campaignID, session.ID); err != nil {
				return errSessionMoved // the lock is held: nothing was written
			}
			return fn(tx, h, session.ID)
		})
		if !errors.Is(err, errSessionMoved) {
			return true, err
		}
		if try >= maxSessionTries {
			return true, connect.NewError(connect.CodeAborted, errors.New("the session keeps changing: try again"))
		}
	}
}

// tellVitalsAfter collects the vitals of the characters as they stand once the transaction committed, each to the master and the
// character's player (the hint of publishVitals). A character whose vitals cannot be read is left out: the hint only says "read again".
func (s *Service) tellVitalsAfter(h *hints, campaignID string, characterIDs ...string) {
	h.after(func(ctx context.Context, say sayFn) {
		for _, id := range characterIDs {
			if v, err := s.vitals.GetVitals(ctx, campaignID, id); err == nil {
				say(campaignID, vitalsHint(v))
			}
		}
	})
}

// tellEncounterAfter collects what PublishEncounterChanged tells of a combat (the combat, its log for the master, the vitals of
// the table and the fog), once the transaction committed.
func (s *Service) tellEncounterAfter(h *hints, campaignID, encounterID string) {
	h.after(func(ctx context.Context, say sayFn) { s.tellEncounterByID(ctx, say, campaignID, encounterID) })
}

// tellEncounterRowAfter collects the hint that a combat changed (publishEncounterChanged), once the transaction committed: the
// fog is read then, so the players are told what they see of the combat as it stands.
func (s *Service) tellEncounterRowAfter(h *hints, campaignID string, enc playdb.Encounter) {
	h.after(func(ctx context.Context, say sayFn) { s.tellEncounterChanged(ctx, say, campaignID, enc) })
}

// revivifyChangedEvent is the hint that the casts of Revivify outside a combat changed, for the master and the caster's player.
func revivifyChangedEvent(casterUserID string) live.Event {
	return live.Event{
		Audience: live.Audience{Master: true, UserID: casterUserID},
		Message: &playv1.WatchGameSessionResponse{Event: &playv1.WatchGameSessionResponse_RevivifyChanged_{
			RevivifyChanged: &playv1.WatchGameSessionResponse_RevivifyChanged{},
		}},
	}
}

// toldBy is who hears of what the write noted, as its keyed event keeps it; it takes the notes, which tellEffects tells.
func (s *Service) toldBy(ctx context.Context, c *combatTx) (*castrow.Told, error) {
	n := c.hints.news
	c.hints.news = castNews{}
	var to viewers
	var party []link.Character
	var err error
	if n.campaignID != "" {
		if to, err = s.castHearers(ctx, c.tx, n); err != nil {
			return nil, err
		}
	}
	if n.campaignID != "" || c.setupChanged {
		if party, err = s.roster.CombatParty(ctx, c.tx, c.session.CampaignID); err != nil {
			return nil, err
		}
	}
	t := castrow.ToldOf(n.campaignID != "", to.all, to.users, party, c.told)
	t.Creatures, t.Setup = c.creaturesLeft, c.setupChanged
	t.SetupAll = c.setupAll
	for _, ch := range party {
		if slices.Contains(c.setupUsers, ch.PlayerUserID) {
			t.SetupOwners = append(t.SetupOwners, ch.ID)
		}
	}
	return t, nil
}

// tellEffects tells what t keeps, the same for a write and for its retry: the hint of the casts, then vitals, or on a retry
// the vitals as they stand. With nothing kept, the master alone hears the hint.
func (s *Service) tellEffects(ctx context.Context, tx pgx.Tx, h *hints, campaignID string, t *castrow.Told, vitals []*playv1.CharacterVitals) error {
	if t == nil {
		h.tell(campaignID, castsChangedEvent(true))
		return nil
	}
	if t.Casts {
		party, err := s.roster.CombatParty(ctx, tx, campaignID)
		if err != nil {
			return err
		}
		tellTo(h, campaignID, true, viewers{all: t.Everyone}.union(usersViewers(t.Users(party))).audiences(), castsChangedMessage)
		tellCreaturesAgain(h, campaignID, t.Creatures, party)
	}
	for _, v := range vitals {
		if v != nil {
			h.tell(campaignID, vitalsHint(v))
		}
	}
	if h.replayed {
		s.tellVitalsAfter(h, campaignID, t.Vitals...)
	}
	if h.replayed && t.Setup {
		return s.tellSetupAgain(ctx, tx, h, campaignID, t)
	}
	return nil
}

// tellSetupAgain tells the combat in setup changed, on a retry, while it is still in setup.
func (s *Service) tellSetupAgain(ctx context.Context, tx pgx.Tx, h *hints, campaignID string, t *castrow.Told) error {
	q := s.queries.WithTx(tx)
	session, err := q.GetOpenGameSession(ctx, campaignID)
	if err != nil {
		return fmt.Errorf("find the open session: %w", err)
	}
	enc, err := setupEncounter(ctx, q, session.ID)
	if err != nil || enc == nil {
		return err
	}
	party, err := s.roster.CombatParty(ctx, tx, campaignID)
	if err != nil {
		return err
	}
	r := endReaders{all: t.SetupAll}
	for _, ch := range party {
		if ch.PlayerUserID != "" && slices.Contains(t.SetupOwners, ch.ID) {
			r.own = append(r.own, playdb.Combatant{UserID: &ch.PlayerUserID})
		}
	}
	s.tellSetup(h, campaignID, *enc, r)
	return nil
}

// tellSetup tells that a combat in setup changed, to the master and the players of r, once the change committed.
func (s *Service) tellSetup(h *hints, campaignID string, enc playdb.Encounter, r endReaders) {
	h.after(func(ctx context.Context, say sayFn) {
		cs, err := s.queries.ListCombatants(ctx, enc.ID)
		if err != nil {
			s.logger.ErrorContext(ctx, "play: cannot read the combatants of a combat in setup", "error", err)
			r.all = true // the hint only says "read it again"
		}
		s.tellReaders(ctx, say, campaignID, enc, cs, r)
	})
}

// tellCreaturesAgain tells, on a retry, the players whose creatures the first call sent away (it told them as it did).
func tellCreaturesAgain(h *hints, campaignID string, left []string, party []link.Character) {
	for _, ch := range party {
		if h.replayed && slices.Contains(left, ch.ID) {
			h.tell(campaignID, creaturesChangedEvent(ch.PlayerUserID))
		}
	}
}
