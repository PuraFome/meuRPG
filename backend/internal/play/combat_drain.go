package play

import (
	"context"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The heal a spell takes from the damage it dealt (SRD 5.1, Vampiric Touch: the caster regains half the damage dealt).

// drainSpell is the spell whose damage heals its caster by half of it.
const drainSpell = "spell:vampiric-touch"

// drainHeal heals the caster of a drain spell by half the damage dealt.
// The half rounds down and the heal stops at the maximum; the heal is a line of the log, written just before the event of the damage.
// It answers the caster's vitals when the caster is a player's character.
// Every hit that landed writes the line, with a heal of 0 when half the damage rounds to nothing, so no absence tells how little it dealt.
func (s *Service) drainHeal(ctx context.Context, c *combatTx, p playdb.PendingDamage, caster, target playdb.Combatant, dealt int32) (*playv1.CharacterVitals, error) {
	if p.AttackKey != drainSpell || p.Healing {
		return nil, nil
	}
	hit, vit, err := s.healCombatant(ctx, c, caster, dealt/2)
	if err != nil {
		return nil, err
	}
	return vit, insertEvent(ctx, c, eventActionTaken, &c.actorUserID, nil, actionEvent{
		Round: c.enc.Round, Secret: secretOf(caster, target), Actor: caster.ID, Key: p.AttackKey, Heal: true, Amount: hit.Amount,
		Before: hit.Before, After: hit.After, DeathBefore: hit.DeathBefore, DrainOf: p.ID,
	})
}

// takeBackDrain takes back the heal a drain spell's damage gave its caster.
// The heal is found by its link to the pending damage, whatever else the landing wrote.
// A heal an earlier undo took back is skipped.
// The caster's hit points are as they were, and the line goes. A heal that gave the caster nothing
// keeps no hit points to put back: its line goes with the damage all the same.
func (s *Service) takeBackDrain(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, last playdb.ListRecentSessionEventsRow, pending string) error {
	at := slices.IndexFunc(recent, func(e playdb.ListRecentSessionEventsRow) bool { return e.ID == last.ID })
	undone := map[string]bool{}
	for _, older := range recent[at+1:] {
		if older.Kind == eventActionUndone {
			markUndone(undone, older.Payload)
			continue
		}
		pe, ok := drainOf(older, pending)
		if !ok || undone[older.ID] {
			continue
		}
		if err := s.putBackDrained(ctx, c, run, pe); err != nil {
			return err
		}
		run.alsoUndone, run.back = append(append(run.alsoUndone, older.ID), pe.linesBefore()...), append(run.back, older.Payload...)
		return nil // a landing wrote one heal: older ones were taken back already
	}
	return nil
}

// putBackDrained gives a drain spell's caster the hit points it had before the heal, if the heal kept them.
func (s *Service) putBackDrained(ctx context.Context, c *combatTx, run *undoRun, heal actionEvent) error {
	if heal.Before == nil {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	u := &undoer{s: s, c: c, cs: cs}
	if who, ok := u.find(heal.Actor); ok {
		if err := u.putCreatureOrVitals(ctx, who, *heal.Before, heal.DeathBefore); err != nil {
			return err
		}
	}
	run.vitals = append(run.vitals, u.vitals...)
	return nil
}

// drainOf reads the event of the heal a drain spell's damage with the pending id gave; ok is false for any other event.
func drainOf(row playdb.ListRecentSessionEventsRow, pending string) (ev actionEvent, ok bool) {
	ev, err := readEvent(row.Payload)
	if err != nil {
		return ev, false
	}
	return ev, pending != "" && ev.DrainOf == pending
}
