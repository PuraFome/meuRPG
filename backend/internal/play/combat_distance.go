package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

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

// distanceAim takes the distance of an attack on a target (distance.Attack.Take), and words its refusal.
func distanceAim(theatre, master, replay bool, stored beside.State, shape attackShape, said playv1.AttackDistance, attacker, target playdb.Combatant) (distance.Aim, error) {
	aim, err := shape.far().Take(distance.Ask{Said: said, Master: master, Beside: stored.Has(attacker.ID, target.ID), OnMap: !theatre, Self: attacker.ID == target.ID, Replay: replay})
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
func askedFromOtherDistance(ctx context.Context, c *combatTx, requestID string) (bool, error) {
	if c.far.Key() == "" {
		return false, nil
	}
	other, err := c.q.RollModeAskedFromOtherDistance(ctx, playdb.RollModeAskedFromOtherDistanceParams{EncounterID: &c.enc.ID, RequestID: requestID, Distance: c.far.Key()})
	if err != nil {
		return false, fmt.Errorf("read the distance of the roll mode request: %w", err)
	}
	return other, nil
}
