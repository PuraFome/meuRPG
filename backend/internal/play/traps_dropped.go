package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// TokenDropped implements maps.TrapFirer: the master dropped a player's
// character's token on a square, and the armed "Ao entrar na área" traps whose area
// holds it fire (during a session, while no combat runs on the map; in a combat the
// character's moves are the combat's). It says whether any fired. A failure is the maps module's to log.
func (s *Service) TokenDropped(ctx context.Context, campaignID, mapID, characterID, actorUserID string, at grid.Square) (bool, error) {
	traps, err := s.trapsDroppedOn(ctx, nil, campaignID, mapID, at)
	if err != nil {
		return false, err
	}
	fired := false
	for _, t := range traps {
		targets := []string{characterID}
		if t.Spec.GetEffect().GetTargets() != rulesv1.TrapTargets_TRAP_TARGETS_MANUAL {
			targets = nil // everyone standing in the area, the one that landed included
		}
		one, err := s.fireDropped(ctx, campaignID, actorUserID, t, targets, nil)
		if err != nil {
			return fired, err
		}
		fired = fired || one
	}
	return fired, nil
}

// TrapsToFire implements maps.TrapFirer, reading through tx: the ids of the traps a token dropped on the square fires, by the same rule as TokenDropped
// (trapsDroppedOn): none when no session is open, in theatre, or while a combat runs on the map.
func (s *Service) TrapsToFire(ctx context.Context, tx pgx.Tx, campaignID, mapID string, at grid.Square) ([]string, error) {
	traps, err := s.trapsDroppedOn(ctx, tx, campaignID, mapID, at)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(traps))
	for _, t := range traps {
		ids = append(ids, t.PointID)
	}
	return ids, nil
}

// CreatureDropped implements maps.TrapFirer: the master dropped a creature of a
// player's character on a square (the maps module hands the drop to the traps), and the armed
// "Ao entrar na área" traps whose area holds it fire, as for a character's token: the
// characters standing in the area are caught with it, or only the creature when the
// trap picks its targets by hand. The creature's part is a line only: no hit points
// are stored for it outside a combat (as for an NPC), so nothing waits for the master.
func (s *Service) CreatureDropped(ctx context.Context, campaignID, mapID string, creature maplink.MapCreature, actorUserID string, at grid.Square) error {
	traps, err := s.trapsDroppedOn(ctx, nil, campaignID, mapID, at)
	if err != nil {
		return err
	}
	for _, t := range traps {
		var targets []string // everyone standing in the area
		if t.Spec.GetEffect().GetTargets() == rulesv1.TrapTargets_TRAP_TARGETS_MANUAL {
			targets = []string{} // only the creature
		}
		if _, err := s.fireDropped(ctx, campaignID, actorUserID, t, targets, []maplink.MapCreature{creature}); err != nil {
			return err
		}
	}
	return nil
}

// trapsDroppedOn are the traps of trapsReadyOn whose area holds the square a token or a creature was
// dropped on.
func (s *Service) trapsDroppedOn(ctx context.Context, tx pgx.Tx, campaignID, mapID string, at grid.Square) ([]maplink.Trap, error) {
	ready, err := s.trapsReadyOn(ctx, tx, campaignID, mapID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(ready, func(t maplink.Trap) bool { return !t.Covers(at) }), nil
}

// TrapsReady implements maps.TrapFirer: the traps a move outside a combat stops at (trapsReadyOn).
func (s *Service) TrapsReady(ctx context.Context, tx pgx.Tx, campaignID, mapID string) ([]maplink.Trap, error) {
	return s.trapsReadyOn(ctx, tx, campaignID, mapID)
}

// trapsReadyOn are the armed "Ao entrar na área" traps of the map when a landing in their area may fire
// them, and none otherwise: only during a session (the vitals and the history need one), and not while a
// combat runs on the map, where the moves are the combat's, nor in a combat without a map, which has no
// traps (RN-25).
func (s *Service) trapsReadyOn(ctx context.Context, tx pgx.Tx, campaignID, mapID string) ([]maplink.Trap, error) {
	if s.traps == nil {
		return nil, nil
	}
	q := queriesIn(s.queries, tx)
	session, err := q.GetOpenGameSession(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the open session: %w", err)
	}
	if theatre, err := theatreRunning(ctx, q, session.ID); err != nil || theatre {
		return nil, err
	}
	if _, inCombat, err := runningEncounterIn(ctx, q, session.ID, mapID); err != nil || inCombat {
		return nil, err
	}
	traps, err := s.traps.Traps(ctx, tx, campaignID, mapID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(traps, func(t maplink.Trap) bool { return !t.Armed() || !t.OnEnter }), nil
}

// fireDropped fires a trap a token or a creature was dropped in, outside a combat, and tells the
// streams. A trap fired or disarmed since it was read does not fire twice. It says whether it fired now.
func (s *Service) fireDropped(ctx context.Context, campaignID, actorUserID string, t maplink.Trap, targets []string, creatures []maplink.MapCreature) (bool, error) {
	fired, _, _, err := s.fireOutsideCombat(ctx, campaignID, actorUserID, "", nil, t, targets, creatures, false, "")
	if err != nil && connect.CodeOf(err) == connect.CodeFailedPrecondition {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	s.logFiring(ctx, fired, false) // the streams were told in the transaction
	return true, nil
}
