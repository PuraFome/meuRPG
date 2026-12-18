package play

import (
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A spell cast outside a combat does not reach a creature behind total cover (SRD 5.1, "A Clear Path to the Target"), as in a
// combat (RN-32). The walls are the ones the player knows of the session's current map (RN-10); the master is not held to it.

// knownTerrain is the terrain the player knows of the session's current map (the whole map without the fog); false without a
// map, a grid or a source of terrain.
func (s *Service) knownTerrain(ctx context.Context, tx pgx.Tx, session playdb.GameSession, userID string) (grid.Terrain, bool, error) {
	if s.terrain == nil || session.CurrentMapID == nil {
		return grid.Terrain{}, false, nil
	}
	t, err := s.terrain.Terrain(ctx, tx, session.CampaignID, *session.CurrentMapID)
	if connect.CodeOf(err) == connect.CodeNotFound || (err == nil && t.Validate() != nil) {
		return grid.Terrain{}, false, nil
	}
	if err != nil {
		return grid.Terrain{}, false, fmt.Errorf("read the map's terrain: %w", err)
	}
	known, err := s.knownOf(ctx, tx, session, userID)
	if err != nil {
		return grid.Terrain{}, false, err
	}
	if known == nil || known.Grid != t.Grid {
		return t.ForPlayers(), true, nil
	}
	return *known, true, nil
}

// knownOf is what the player sees or remembers of the session's current map, nil without the fog.
func (s *Service) knownOf(ctx context.Context, tx pgx.Tx, session playdb.GameSession, userID string) (*grid.Terrain, error) {
	if s.fog == nil {
		return nil, nil
	}
	sight, err := s.fog.CombatSight(ctx, session.CampaignID, *session.CurrentMapID)
	if err != nil || sight == nil {
		return nil, err
	}
	known, err := sight.KnownTerrain(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("read the terrain the player knows: %w", err)
	}
	return &known, nil
}

// coverFrom says whether a character stands behind total cover from the caster, on the terrain the player knows; false for
// everyone for the master, and without a map, a grid or a token.
func (s *Service) coverFrom(ctx context.Context, tx pgx.Tx, session playdb.GameSession, master bool, userID, casterID string, pos map[string]grid.Square) (func(string) bool, error) {
	none := func(string) bool { return false }
	from, placed := pos[casterID]
	if master || !placed {
		return none, nil
	}
	t, ok, err := s.knownTerrain(ctx, tx, session, userID)
	if err != nil || !ok {
		return none, err
	}
	return func(id string) bool {
		to, placed := pos[id]
		return placed && id != casterID && t.CoverBetween(from, to, nil) == grid.CoverTotal
	}, nil
}

// checkCover refuses, for a player, a target of a spell that is not an area behind total cover on the map.
func (s *Service) checkCover(ctx context.Context, c *combatTx, master bool, userID string, plan castPlan) error {
	if plan.osp.Spell.Area {
		return nil
	}
	pos, err := s.tokenSquares(ctx, c.tx, c.session)
	if err != nil {
		return err
	}
	behind, err := s.coverFrom(ctx, c.tx, c.session, master, userID, plan.g.caster.ID, pos)
	if err != nil {
		return err
	}
	for _, t := range plan.g.targets {
		if behind(t.ID) {
			return errCoverTotal()
		}
	}
	return nil
}
