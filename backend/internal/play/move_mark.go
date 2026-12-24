package play

import (
	"context"
	"fmt"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/effectmods"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The mark of a weapon attack cantrip (#868): an effect on whoever it hits, until the start of the caster's next turn.
// The first time the creature moves on its own the mark is spent and its damage waits to be rolled, as a zone's does.

// moveMarkLabel is what the players who see the marked creature read on it.
const moveMarkLabel = "Sofre dano se se mover"

// moveMarkWhy is the reason on the log line of the damage a mark fires.
const moveMarkWhy = "moved"

// landMoveMark puts the mark on the target of a cantrip's hit that stands, with the dice of the caster's level now.
func (s *Service) landMoveMark(ctx context.Context, c *combatTx, p playdb.PendingDamage, spell string) error {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	caster, casts := combatantByID(cs, conv.OrZero(p.AttackerID))
	target, hit := combatantByID(cs, p.TargetID)
	if !casts || !hit {
		return nil
	}
	adds, err := s.cantripAddsOf(ctx, c.tx, c.session.CampaignID, p.AttackKey, caster)
	if err != nil || adds == nil || adds.OnMove == nil {
		return err
	}
	_, err = s.addEffects(ctx, c, cs, effectSpec{
		key: spell, sourceKind: "spell", caster: &caster, eachCaster: true, group: p.ID, targets: []playdb.Combatant{target},
		dur:       durationSpec{Kind: rules.EffectDurationUntilStartOfTurnOf, Anchor: caster.ID},
		label:     moveMarkLabel,
		modifiers: []rules.EffectModifier{effectmods.MoveMark(*adds.OnMove)},
	})
	return err
}

// fireMoveMarks spends the marks of a creature that moved on its own: each leaves the creature (the move's event keeps
// the row, so its undo puts it back) and opens its damage. who is the creature as it stands after the move.
func (s *Service) fireMoveMarks(ctx context.Context, c *combatTx, cs []playdb.Combatant, who playdb.Combatant) error {
	rows, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	cs = slices.Clone(cs) // whoever sees the creature reads it where it stands now
	if i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == who.ID }); i >= 0 {
		cs[i] = who
	}
	fired := false
	for _, st := range rows {
		mark, ok := effectmods.MoveMarkOf(effectModifiers(st))
		caster, here := combatantByID(cs, conv.OrZero(st.SourceID))
		if st.CombatantID != who.ID || !ok || !here {
			continue
		}
		c.endedEffects = append(c.endedEffects, st)
		if err := c.q.DeleteLastingEffect(ctx, st.ID); err != nil {
			return fmt.Errorf("spend the mark: %w", err)
		}
		fired = true
		if err := s.openMarkDamage(ctx, c, cs, caster, who, conv.OrZero(st.SourceKey), mark); err != nil {
			return err
		}
	}
	if !fired {
		return nil
	}
	return s.refreshCombatants(ctx, c, who.ID)
}

// withSpentMarks takes the marks a move spent off the change's ended effects and keeps them on the move's event, when
// a trap it sprang is the change's own event: the undo of the move puts them back and takes their damage, the undo of the
// firing does not.
func (c *combatTx) withSpentMarks(made actionEvent) actionEvent {
	c.endedEffects = slices.DeleteFunc(c.endedEffects, func(st playdb.CombatantState) bool {
		_, mark := effectmods.MoveMarkOf(effectModifiers(st))
		if mark {
			made.Restore = append(made.Restore, st)
		}
		return mark
	})
	return made
}

// openMarkDamage opens the damage of a spent mark. When the caster's player does not see the creature, the damage is
// the master's alone: it has no attacker, holds nothing, and no player reads its line.
func (s *Service) openMarkDamage(ctx context.Context, c *combatTx, cs []playdb.Combatant, caster, who playdb.Combatant, spell string, mark rules.EffectModifier) error {
	quiet := false
	if caster.Kind == kindPlayer && caster.UserID != nil {
		var err error
		if quiet, err = c.unseenBy(ctx, *caster.UserID, who, cs); err != nil {
			return err
		}
	}
	return s.openWaitingDamage(ctx, c, waitingDamage{
		from: caster, to: who, quiet: quiet, dice: rules.DiceFormula{Count: mark.Dice, Sides: mark.Die}, round: c.enc.Round,
		line: lastingEvent{Key: spell, Reason: moveMarkWhy, DType: mark.DamageType},
	})
}

// nameMoveMark says a damage is a mark's, by the spell's name, to who reads its spell (reads): one of no cast and no
// trap whose key is a weapon cantrip's that adds damage on a move. A quiet one keeps the key as its source.
func (s *Service) nameMoveMark(ctx context.Context, campaignID string, out *playv1.PendingDamage, p playdb.PendingDamage, reads bool) {
	key := p.AttackKey
	if p.AttackerID == nil {
		key = conv.OrZero(p.EffectSourceKey)
	}
	if !reads || p.CastID != nil || p.TrapPointID != nil || !isSpellKey(key) {
		return
	}
	content, err := s.roster.RulesContent(ctx, nil, campaignID)
	if err != nil {
		s.logger.WarnContext(ctx, "play: cannot read the rules content", "error", err)
		return
	}
	out.MoveMarkNamePt = content.MoveMarkName(key)
}

// fireSpendMarks is fireMoveMarks for a combat without a map: any movement spent moves the creature, a high jump does not.
func (s *Service) fireSpendMarks(ctx context.Context, c *combatTx, cs []playdb.Combatant, who playdb.Combatant, spent actionEvent) error {
	if spent.CostDFt <= 0 || spent.Jump == jumpKeys[playv1.JumpKind_JUMP_KIND_HIGH] {
		return nil
	}
	return s.fireMoveMarks(ctx, c, cs, who)
}

// fireOnMove fires the marks of the mover after a move others react to (leavesAndLands): a push, a pull, a placement,
// a forced move, a high jump and being carried or dragged are none.
func (s *Service) fireOnMove(ctx context.Context, a *moveAttempt) error {
	if !a.leavesAndLands() {
		return nil
	}
	return s.fireMoveMarks(ctx, a.c, a.cs, a.moved)
}
