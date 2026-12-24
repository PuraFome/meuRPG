package play

import (
	"context"
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/statblock"
)

// fillFigures gives the master the damage figures of the attacks of an NPC or a creature with a stat block (RN-20).
func (s *Service) fillFigures(ctx context.Context, campaignID string, opts *rulesv1.TurnOptions, targets []*playv1.AttackTargets, v combatViewer, who playdb.Combatant, reads *turnReads) error {
	if !v.mayGoPast() || !holdsHP(who) {
		return nil
	}
	key, err := s.monsterKeyIn(ctx, nil, campaignID, who)
	if err != nil || key == "" {
		return err
	}
	content, err := s.roster.RulesContent(ctx, nil, campaignID)
	if err != nil {
		return err
	}
	plan, ok := content.MonsterPlan(key)
	if !ok {
		return nil
	}
	sheet, err := reads.sheetOf(ctx)
	if err != nil {
		return err
	}
	statblock.Figures(opts, targets, plan, sheet.Attacks, statblock.State{Chosen: who.AttackFigures, HalfHP: halfHitPoints(who)})
	holds, err := s.queries.ListHolds(ctx, who.EncounterID)
	if err != nil {
		return err
	}
	statblock.Held(targets, plan, sheet.Attacks, holdsAs(holds), who.ID)
	return nil
}

// halfHitPoints says the hit points are at or below half of the maximum, temporary ones left out.
func halfHitPoints(who playdb.Combatant) bool {
	return who.HpCurrent != nil && who.HpMax != nil && 2**who.HpCurrent <= *who.HpMax
}

// figureBack puts back the damage figures the attack changed (#1034).
func (u *undoer) figureBack(ctx context.Context, ev actionEvent) error {
	if ev.FiguresBefore == nil {
		return nil
	}
	if err := u.c.q.SetCombatantAttackFigures(ctx, playdb.SetCombatantAttackFiguresParams{ID: ev.Actor, AttackFigures: *ev.FiguresBefore}); err != nil {
		return fmt.Errorf("put the damage figures back: %w", err)
	}
	return nil
}

// readsFigures says the viewer reads which damage figure of a stat block a damage has: it tells the size, the grip or the hit
// points of a monster, so it is the master's alone (RN-20).
func (v combatViewer) readsFigures() bool { return v.master }
