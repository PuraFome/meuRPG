package play

import (
	"context"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/statblock"
)

// fillFigures gives the master the damage figures of the attacks of an NPC or a creature with a stat block (RN-20).
func (s *Service) fillFigures(ctx context.Context, campaignID string, opts *rulesv1.TurnOptions, v combatViewer, who playdb.Combatant, reads *turnReads) error {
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
	half := who.HpCurrent != nil && who.HpMax != nil && 2**who.HpCurrent <= *who.HpMax
	statblock.Figures(opts, plan, sheet.Attacks, half)
	return nil
}
