package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
	"github.com/PuraFome/meuRPG/backend/internal/play/distance"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// How far the target is in a combat without a map (RN-25): the attacker says it, play/distance says
// what it is worth, and this file reads and keeps what play needs of it.

// far is the attack as its distance reads it.
func (s attackShape) far() distance.Attack {
	return distance.Attack{Melee: s.Melee, Thrown: s.Thrown, ReachFt: s.MeleeReachFt, RangeFt: s.RangeFt, LongFt: s.LongRangeFt}
}

// measured is the distance the attack is read at: the one taken without a map, else the squares'.
func (s attackShape) measured(dist int32, known bool) (int32, bool) {
	if s.farFt > 0 {
		return s.farFt, true
	}
	return dist, known
}

// replaying says the request run is one the server kept: a die's answer or a reaction window's replay.
func (c *combatTx) replaying(ctx context.Context) bool {
	_, answering := heldReplyOf(ctx)
	return answering || c.replay != nil
}

// distanceAim takes the distance of an attack on a target in a combat without a map; the zero Aim on a map,
// where none may be said, and for a caster as its own target, who is asked nothing. A request the server
// kept has the distance it was taken at, and nothing judges it again.
func distanceAim(theatre, master, replay bool, stored beside.State, shape attackShape, said playv1.AttackDistance, attacker, target playdb.Combatant) (distance.Aim, error) {
	if aim, ok := shape.far().Held(said); ok && replay && theatre {
		return aim, nil
	}
	switch {
	case !theatre && said != playv1.AttackDistance_ATTACK_DISTANCE_UNSPECIFIED:
		return distance.Aim{}, connect.NewError(connect.CodeInvalidArgument, errors.New("distance is for a combat without a map"))
	case !theatre || attacker.ID == target.ID:
		return distance.Aim{}, nil
	}
	aim, err := shape.far().Take(distance.Ask{Said: said, Master: master, Beside: stored.Has(attacker.ID, target.ID)})
	switch {
	case errors.Is(err, distance.ErrNotBeside):
		return aim, connect.NewError(connect.CodePermissionDenied, err)
	case err != nil:
		return aim, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return aim, nil
}

// errBeyondReach is what a player gets for a target beyond the attack's reach without a map: no feet are
// missing, as none were measured.
func errBeyondReach() error {
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH, "the target is beyond the attack's range")
}

// askedFromOtherDistance says the request a roll uses was asked from another distance than the roll's.
// A request of before the distance was kept says none, and accepts any.
func askedFromOtherDistance(ctx context.Context, c *combatTx, requestID string) (bool, error) {
	if c.far.Key() == "" {
		return false, nil
	}
	asked, err := c.q.GetRollModeAskedDistance(ctx, playdb.GetRollModeAskedDistanceParams{EncounterID: &c.enc.ID, RequestID: requestID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("read the distance of the roll mode request: %w", err)
	}
	return asked != "" && asked != c.far.Key(), nil
}
