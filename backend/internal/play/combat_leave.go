package play

import (
	"context"
	"fmt"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Who leaves a combat before it ends: the master takes a combatant out (RemoveCombatant).

// removalEvent is what the removal writes, with its line of the log in a running fight; gone then gets who leaves.
func removalEvent(ctx context.Context, c *combatTx, cs []playdb.Combatant, target playdb.Combatant, gone *[]playdb.Combatant) (actionEvent, error) {
	ev := actionEvent{Actor: target.ID, NowHidden: target.Hidden}
	if c.enc.Status != statusActive {
		return ev, nil
	}
	*gone = leavingWith(cs, target)
	ev.Round, ev.Left = c.enc.Round, target.Label
	return c.stamp(ctx, eventCombatantRemoved, ev) // who saw an NPC leave is read while it still stands there
}

// leavingWith is who leaves with the combatant, itself first: a player's character takes its creatures.
func leavingWith(cs []playdb.Combatant, target playdb.Combatant) []playdb.Combatant {
	out := []playdb.Combatant{target}
	for _, o := range cs {
		if target.Kind == kindPlayer && isCreature(o) && o.CharacterID == target.CharacterID {
			out = append(out, o)
		}
	}
	return out
}

// leaveFight gives a player's character that leaves a running fight what the fight's end would give it (RN-22), and
// leaves its token, and its creatures', where they stood. Any other leaver, and a fight in setup, gives back the effects.
func (s *Service) leaveFight(ctx context.Context, c *combatTx, cs, gone []playdb.Combatant, who playdb.Combatant) error {
	only := []playdb.Combatant{who}
	if c.enc.Status != statusActive || who.Kind != kindPlayer {
		return s.effectRowsToCharacters(ctx, c, cs, only)
	}
	if err := s.endFrenziedRages(ctx, c, only); err != nil {
		return err
	}
	if err := s.giveBackHoldings(ctx, c, cs, only); err != nil {
		return err
	}
	if c.enc.MapID == nil {
		return nil
	}
	return s.moveTokensToTheirSquares(ctx, c, gone)
}

// mayLeave checks that the combatant may leave: not while a damage still names it.
func mayLeave(ctx context.Context, c *combatTx, cs []playdb.Combatant, target playdb.Combatant) error {
	// A damage still to roll or to apply that names the combatant (as the attacker or
	// as the target) goes with it, and the log would keep an attack whose damage never
	// lands: the master rolls, applies or discards it first.
	open, err := c.q.ListOpenPendingDamages(ctx, c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the pending damage: %w", err)
	}
	if slices.ContainsFunc(open, func(p playdb.PendingDamage) bool {
		return !emptyHit(p) && (p.TargetID == target.ID || conv.OrZero(p.AttackerID) == target.ID) && slices.ContainsFunc(cs, func(o playdb.Combatant) bool { return o.ID == p.TargetID }) // a dismissed target's holds nothing
	}) {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_PENDING_DAMAGE, "a damage is still to roll or to apply")
	}
	return nil
}

// clearTheWay takes the combatant's creatures out and gives a mount it rides its own place back, before the turn is
// settled; it returns the combatants and the leaver as they stand then.
func (s *Service) clearTheWay(ctx context.Context, c *combatTx, cs []playdb.Combatant, target playdb.Combatant) ([]playdb.Combatant, playdb.Combatant, error) {
	cs, err := s.releaseCreatures(ctx, c, cs, target)
	if err != nil {
		return nil, target, err
	}
	if now, ok := combatantByID(cs, target.ID); ok {
		target = now // the turn may have moved with its creatures
	}
	cs, _, err = releaseMountOf(ctx, c, cs, target)
	return cs, target, err
}

// dropOwned takes the creatures out and reads the combatants again: the turn and the order as they stand now.
func (s *Service) dropOwned(ctx context.Context, c *combatTx, cs, owned []playdb.Combatant) ([]playdb.Combatant, error) {
	if _, _, err := s.dropCombatants(ctx, c, cs, owned, false); err != nil {
		return nil, err
	}
	return listCombatants(ctx, c)
}

// releaseCreatures writes back the hit points of the creatures that leave with the combatant,
// and returns the combatants that are left. A player's character takes its creatures out
// with it; a creature that leaves keeps the hit points it has.
func (s *Service) releaseCreatures(ctx context.Context, c *combatTx, cs []playdb.Combatant, target playdb.Combatant) ([]playdb.Combatant, error) {
	var err error
	if target.Kind == kindPlayer {
		owned := slices.DeleteFunc(slices.Clone(cs), func(o playdb.Combatant) bool { return !isCreature(o) || o.CharacterID != target.CharacterID })
		if len(owned) > 0 {
			if err := s.writeBackCreatures(ctx, c, owned); err != nil {
				return nil, err
			}
			if cs, err = s.dropOwned(ctx, c, cs, owned); err != nil {
				return nil, err
			}
		}
	}
	if isCreature(target) {
		if err := s.writeBackCreatures(ctx, c, []playdb.Combatant{target}); err != nil {
			return nil, err
		}
	}
	return cs, nil
}
