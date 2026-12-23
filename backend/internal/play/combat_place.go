package play

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// placement picks the squares of the combatants that come to a map without one (space.Placement).
type placement struct{ *space.Placement }

// newPlacement is the placement among cs. center is the middle of the fight: the
// battle point when the combat came from one on this very map, else nil.
func newPlacement(terrain grid.Terrain, cs []playdb.Combatant, center *grid.Square) *placement {
	var bodies []space.Body
	for _, c := range cs {
		if placed(c) {
			bodies = append(bodies, space.Body{At: squareOfCombatant(c), Party: c.Kind == kindPlayer})
		}
	}
	return &placement{space.NewPlacement(terrain, bodies, center)}
}

// next is the square for one more combatant.
func (p *placement) next() (grid.Square, bool) { return p.Next() }

// placementFor reads what the placement needs in the transaction: the terrain, the
// battle point the combat came from, and who stands where in cs.
func (s *Service) placementFor(ctx context.Context, c *combatTx, cs []playdb.Combatant) (*placement, error) {
	terrain, err := s.terrainOf(ctx, c.tx, c.session.CampaignID, c.enc)
	if err != nil {
		return nil, err
	}
	var center *grid.Square
	if c.enc.MapPointID != nil && c.enc.MapID != nil {
		point, err := s.maps.BattlePoint(ctx, c.tx, c.session.CampaignID, *c.enc.MapPointID)
		switch {
		case connect.CodeOf(err) == connect.CodeNotFound: // the master took the point away: the middle of the map
		case err != nil:
			return nil, fmt.Errorf("read the battle point: %w", err)
		case point.MapID == *c.enc.MapID: // a fight on another map is not where the point is
			col, row := squareOf(link.Grid{Columns: int32(terrain.Grid.Columns), Rows: int32(terrain.Grid.Rows)}, point.XBP, point.YBP) //nolint:gosec // a grid is at most 200 by 400
			center = &grid.Square{Col: int(col), Row: int(row)}
		}
	}
	return newPlacement(terrain, cs, center), nil
}

// placeUnplaced puts every NPC of the combat that has no square on one, by the
// placement rule, so a combat on a map never starts with creatures off it. A map
// with no room left leaves the rest where they are. It returns the combatants as
// they are afterwards.
func (s *Service) placeUnplaced(ctx context.Context, c *combatTx, cs []playdb.Combatant) ([]playdb.Combatant, error) {
	if isTheatre(c.enc) || !slices.ContainsFunc(cs, func(o playdb.Combatant) bool { return o.Kind == kindNPC && !placed(o) }) {
		return cs, nil
	}
	p, err := s.placementFor(ctx, c, cs)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(cs)
	for i, o := range out {
		if o.Kind != kindNPC || placed(o) {
			continue
		}
		sq, ok := p.next()
		if !ok {
			break
		}
		col, row := clamp32(sq.Col, 0, math.MaxInt32), clamp32(sq.Row, 0, math.MaxInt32)
		if err := c.q.SetCombatantMove(ctx, playdb.SetCombatantMoveParams{
			ID: o.ID, GridCol: &col, GridRow: &row,
			MovementUsedFt: o.MovementUsedFt, MovementUsedDft: o.MovementUsedDft, LastMoveDft: o.LastMoveDft, CoverMark: o.CoverMark,
		}); err != nil {
			return nil, fmt.Errorf("place a combatant: %w", err)
		}
		out[i].GridCol, out[i].GridRow = &col, &row
	}
	return out, nil
}

// errNoRoom is the refusal for a placement on a map with no square left.
func errNoRoom() error {
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NO_FREE_SQUARE, "there is no free square on the map")
}

// errWall is the refusal for a master's move or placement onto a wall.
func errWall() error {
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_WALL_ON_SQUARE, "that square is a wall")
}

var errAlreadyPlaced = connect.NewError(connect.CodeInvalidArgument, errors.New("the combatant is already on the map"))
