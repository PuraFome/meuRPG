package play

// The grapple of a creature's hit (#1476): the hold's row, the restraint that comes and leaves with it, and the
// warning at the attack roll. The rules over plain values are in play/statblock.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/rulewarn"
	"github.com/PuraFome/meuRPG/backend/internal/play/statblock"
)

const condRestrained = "condition:restrained"

// holdOfGrappled is the hold on the grappled combatant, the zero value when there is none.
func holdOfGrappled(ctx context.Context, c *combatTx, grappled string) (playdb.CombatHold, error) {
	h, err := c.q.GetHold(ctx, grappled)
	if errors.Is(err, pgx.ErrNoRows) {
		return playdb.CombatHold{}, nil
	}
	if err != nil {
		return h, fmt.Errorf("read the hold: %w", err)
	}
	return h, nil
}

func holdsAs(holds []playdb.CombatHold) []statblock.Hold {
	out := make([]statblock.Hold, len(holds))
	for i, h := range holds {
		out[i] = statblock.Hold{Grappler: h.GrapplerID, Grappled: h.GrappledID, Action: conv.OrZero(h.ActionKey)}
	}
	return out
}

// keepHeldRestraint keeps the creature restrained when a lasting effect that did so ends and its hold still does.
func keepHeldRestraint(ctx context.Context, c *combatTx, cb playdb.Combatant, conditions []string) ([]string, error) {
	if !slices.Contains(cb.EffectConditions, condRestrained) || slices.Contains(conditions, condRestrained) {
		return conditions, nil
	}
	h, err := holdOfGrappled(ctx, c, cb.ID)
	if err != nil || !h.Restrained {
		return conditions, err
	}
	return append(conditions, condRestrained), nil
}

// checkGrip is the attack roll of an attack that holds as many as it takes already: a player is refused and the master
// is warned.
func (f *attackFlow) checkGrip(ctx context.Context) error {
	if f.v.answersForPlayer() {
		return nil
	}
	holds, err := f.c.q.ListHolds(ctx, f.c.enc.ID)
	if err != nil || len(holds) == 0 {
		return err
	}
	plan, ok, err := f.s.planOfAttack(ctx, f.c, f.attacker, f.attackKey, false)
	if err != nil || !ok || plan.HitCondition == nil {
		return err
	}
	held := statblock.Full(holdsAs(holds), f.attacker.ID, plan.Key, plan.HitCondition.MaxHeld, f.target.ID)
	if held == nil {
		return nil
	}
	full := rulewarn.Break{Rule: playv1.MasterRule_MASTER_RULE_ATTACK_ALREADY_HOLDS, Breaker: f.attacker.ID, Target: f.target.ID, Held: held}
	return f.c.warn.Take(f.v.mayGoPast(), full, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED, "the creature already holds as many as this attack takes"))
}
