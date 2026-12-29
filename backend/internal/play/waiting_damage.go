package play

import (
	"context"
	"fmt"
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A damage that waits to be rolled with no attack behind it: a zone with no saving throw and the mark a cantrip leaves.

// waitingDamage is one such damage. line says what its line of the log reads: the spell, why and the damage type,
// and for a zone its id and the turn it marked. quiet makes it the master's alone.
type waitingDamage struct {
	from, to playdb.Combatant
	quiet    bool
	dice     rules.DiceFormula
	round    int32
	line     lastingEvent
}

// openWaitingDamage opens the pending damage, rolled by whoever rolls the caster's damage, and queues its line.
func (s *Service) openWaitingDamage(ctx context.Context, c *combatTx, w waitingDamage) error {
	if err := shootCaught(ctx, c, slices.Contains(caughtKinds, c.kind)); err != nil {
		return err
	}
	id, err := insertWaitingDamage(ctx, c, w)
	if err != nil {
		return fmt.Errorf("open the waiting damage: %w", err)
	}
	line := w.line
	line.Change, line.Targets, line.Caster = "damage", []string{w.to.ID}, w.from.ID
	c.queueZone(eventZoneTriggered, actionEvent{
		Round: w.round, Secret: w.quiet || w.from.Hidden || w.to.Hidden, Actor: w.from.ID, Target: w.to.ID, Key: line.Key, Pending: id, Lasting: &line,
	})
	return nil
}

// insertWaitingDamage writes the row. A quiet one has no attacker, as the damage of an effect has none: only the master
// lists and rolls it, it holds no turn, and its line says who dealt it (dealerOf).
func insertWaitingDamage(ctx context.Context, c *combatTx, w waitingDamage) (string, error) {
	count, sides, bonus := clamp32(w.dice.Count, 0, 100), clamp32(w.dice.Sides, 0, 100), clamp32(w.dice.Bonus, -1000, 1000)
	if w.quiet {
		p, err := c.q.InsertEffectPendingDamage(ctx, playdb.InsertEffectPendingDamageParams{
			EncounterID: c.enc.ID, TargetID: w.to.ID, Status: pendingAwaitingRoll, DiceCount: count, DiceSides: sides, DiceBonus: bonus,
			DamageType: w.line.DType, Faces: []int32{}, CreatedAt: c.now, EffectSourceKey: &w.line.Key,
		})
		return p.ID, err
	}
	p, err := c.q.InsertPendingDamage(ctx, playdb.InsertPendingDamageParams{
		EncounterID: c.enc.ID, AttackerID: &w.from.ID, TargetID: w.to.ID, AttackKey: w.line.Key, Status: pendingAwaitingRoll,
		DiceCount: count, DiceSides: sides, DiceBonus: bonus, DamageType: w.line.DType, CreatedAt: c.now,
	})
	return p.ID, err
}

// nameWaiting gives the view of a quiet damage still to roll the key of its spell: the row of an effect's damage
// keeps no attack key of its own.
func nameWaiting(out *playv1.PendingDamage, p playdb.PendingDamage) {
	if p.AttackerID == nil && p.EffectSourceKey != nil && p.Status == pendingAwaitingRoll {
		out.AttackKey = *p.EffectSourceKey
	}
}

// mastersAlone says the pending damage is a quiet one still to roll: no attacker, and the master's alone. Every
// other damage with no attacker (a trap's, an effect's) is rolled when it opens.
func mastersAlone(p playdb.PendingDamage) bool {
	return p.AttackerID == nil && p.Status == pendingAwaitingRoll
}

// isSpellKey says the key of a damage is a spell's own, not an attack of the sheet and not a weapon cantrip's line.
func isSpellKey(key string) bool {
	return strings.HasPrefix(key, "spell:") && rules.CantripSpellKey(key) == key
}
