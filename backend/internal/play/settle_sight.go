package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A change of a combat made outside its write (the master's correction, a trap's damage, a revival, a creature that leaves)
// settles the combat as a write does, and a held action may be replayed there. What the players see is read for it as for a
// write: before the transaction (never inside it, see sightForWrite), by SettlingSight, which the transaction checks once it
// holds the session's lock.

type settleSightKey struct{}

// settleSight is the sight read for a settling: nil without a fog. With it go the campaign it was read for and its combat.
type settleSight struct {
	sight                   *fogSight
	campaignID, encounterID string
}

// SettlingSight runs a write that may settle the campaign's combat with what the players see of it in its context: run opens
// the transaction. A combat that changed between the read and the lock makes it read and run again. It implements
// characters.ReviewHost and characters.CreatureHost.
func (s *Service) SettlingSight(ctx context.Context, campaignID string, run func(context.Context) error) error {
	for try := 1; ; try++ {
		v, err := s.readSettleSight(ctx, campaignID)
		if err != nil {
			return err
		}
		if s.afterSightRead != nil && v.sight != nil {
			s.afterSightRead(v.encounterID) // a test changes the combat here
		}
		err = run(context.WithValue(ctx, settleSightKey{}, v))
		if !errors.Is(err, errSightStale) {
			return err
		}
		if try >= maxSightTries {
			return connect.NewError(connect.CodeAborted, errors.New("the combat keeps changing: try again"))
		}
	}
}

// readSettleSight reads the sight of the campaign's open combat: the zero value when there is none or its map has no fog.
func (s *Service) readSettleSight(ctx context.Context, campaignID string) (settleSight, error) {
	none := settleSight{campaignID: campaignID}
	session, err := s.queries.GetOpenGameSession(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, nil
	}
	if err != nil {
		return none, fmt.Errorf("find the open session: %w", err)
	}
	enc, err := s.queries.GetOpenEncounter(ctx, session.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, nil
	}
	if err != nil {
		return none, fmt.Errorf("find the open encounter: %w", err)
	}
	sight, err := s.fogSightOf(ctx, campaignID, enc)
	if err != nil {
		return none, err
	}
	return settleSight{sight: sight, campaignID: campaignID, encounterID: enc.ID}, nil
}

// checkSettleSight refuses, before the transaction writes anything, a sight that is not of the combat as it stands: a combat that
// changed, or no sight where the map has a fog (turned on, or a combat begun, since the read).
func (s *Service) checkSettleSight(ctx context.Context, openEncounter func(context.Context, string) (playdb.Encounter, error), sessionID string) error {
	v, settling := ctx.Value(settleSightKey{}).(settleSight)
	if !settling {
		return nil
	}
	enc, err := openEncounter(ctx, sessionID) // with no combat, the zero row: nothing has a map
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("find the open encounter: %w", err)
	}
	if v.sight == nil {
		if now, err := s.fogSightOf(ctx, v.campaignID, enc); err != nil || now == nil {
			return err
		}
	} else if enc.ID == v.encounterID && enc.Revision == v.sight.rev {
		return nil
	}
	return errSightStale
}

// settlingTx is openTx for a change of a combat made outside its write, with what a write has before a held action can be
// replayed: the service and the sight read for it. It refuses a caller outside SettlingSight, whose replay would be told to all.
func (s *Service) settlingTx(ctx context.Context, c combatTx) (*combatTx, error) {
	v, settling := ctx.Value(settleSightKey{}).(settleSight)
	if !settling {
		return nil, errors.New("a combat is settled only inside SettlingSight")
	}
	c.svc, c.sight = s, v.sight
	return s.openTx(ctx, c)
}
