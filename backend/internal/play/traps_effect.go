package play

import (
	"context"
	"github.com/PuraFome/meuRPG/backend/internal/play/trapdice"
)

// The dice of a fired trap (MR-035) are play/trapdice's; what follows is the part of them that
// reads and writes the combat: the dice the target's effects add to its saving throw.

// trapExtraDice rolls the dice an effect adds to a creature's saving throw against a trap: the app
// rolls them for everyone, as it rolls the trap's d20.
func (s *Service) trapExtraDice(dd []effectDie) ([]effectDie, int, error) {
	return s.rollEffectDice(rollInput{inApp: true}, dd, nil)
}

// spendTrapDice ends the effects whose die a creature's saving throw against the trap used.
func (s *Service) spendTrapDice(ctx context.Context, c *combatTx, outcomes []trapdice.Outcome) error {
	for _, o := range outcomes {
		for _, sv := range o.Saves {
			if err := s.spendOnceEffects(ctx, c, sv.Extra); err != nil {
				return err
			}
		}
	}
	return nil
}
