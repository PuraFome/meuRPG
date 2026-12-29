package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/platform/db"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/settling"
)

// A change of a combat made outside its write (the master's correction, a trap's damage, a revival, a creature that leaves)
// settles the combat as a write does, and a held action may be replayed there. SettlingSight reads the combat and what the
// players see of it before the transaction, never inside it (see sightForWrite). Service.txOn notes the combat as it stands
// under the session's lock, and settlingTx goes on only with the same combat and, with a sight, at the same revision. As
// for a write, a fog turned on between the two reads is not seen.

// errSettleStale is errSightStale for a settling: only SettlingSight reads again for it, never a write made inside it, whose
// next try would meet the same read.
var errSettleStale = errors.New("the combat changed after it was read for a settling")

// settleSight is what one try of SettlingSight carries in its context: the sight, nil without a fog.
type settleSight = settling.Read[*fogSight]

// noteSettling keeps in v, the settling of the context if any, the combat as the attempt that holds the session's lock finds it.
func noteSettling(ctx context.Context, v *settleSight, openEncounter func(context.Context, string) (playdb.Encounter, error), sessionID string) error {
	if v == nil {
		return nil
	}
	enc, err := openEncounter(ctx, sessionID) // with no combat, the zero row
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("find the open encounter: %w", err)
	}
	v.Found(settling.At{ID: enc.ID, Revision: enc.Revision})
	return nil
}

// SettlingSight runs a write that may settle the campaign's combat: run opens the transaction with the context it is given.
// What was read no longer standing under the lock (see settlingTx) makes it read and run again. It implements characters.ReviewHost and
// characters.CreatureHost.
func (s *Service) SettlingSight(ctx context.Context, campaignID string, run func(context.Context) error) error {
	err := db.RetryStale(ctx, s.staleFor, errSettleStale, func() error {
		v := &settleSight{}
		v.Sight, v.Combat, v.Err = s.readSettleSight(ctx, campaignID)
		if s.afterSightRead != nil {
			s.afterSightRead(v.Combat.ID) // a test changes the combat here
		}
		return run(settling.With(ctx, v))
	})
	if errors.Is(err, errSettleStale) {
		return connect.NewError(connect.CodeAborted, errors.New("the combat keeps changing: try again"))
	}
	return err
}

// readSettleSight reads the campaign's open combat, if any, and the sight of it.
func (s *Service) readSettleSight(ctx context.Context, campaignID string) (*fogSight, settling.At, error) {
	session, err := s.queries.GetOpenGameSession(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, settling.At{}, nil
	}
	if err != nil {
		return nil, settling.At{}, fmt.Errorf("find the open session: %w", err)
	}
	enc, err := s.queries.GetOpenEncounter(ctx, session.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, settling.At{}, nil
	}
	if err != nil {
		return nil, settling.At{}, fmt.Errorf("find the open encounter: %w", err)
	}
	sight, err := s.fogSightOf(ctx, campaignID, enc)
	return sight, settling.At{ID: enc.ID, Revision: enc.Revision}, err
}

// settlingTx is openTx for a change of a combat made outside its write, with what a write has before a held action can be
// replayed: the service and the sight read for it. It refuses a caller outside SettlingSight, whose replay would be told to all,
// and a read that is not of the combat the transaction found: another combat, or a sight of an earlier revision of it.
func (s *Service) settlingTx(ctx context.Context, c combatTx) (*combatTx, error) {
	v := settling.Of[*fogSight](ctx)
	switch {
	case v == nil:
		return nil, errors.New("a combat is settled only inside SettlingSight")
	case v.Err != nil:
		return nil, v.Err
	case !v.Same(v.Sight != nil):
		return nil, errSettleStale
	}
	c.svc, c.sight = s, v.Sight
	return s.openTx(ctx, c)
}
