package play

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/statblock"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// turnEvents reads the combat's events, newest first, at the first call and once, as statblock reads them.
func turnEvents(ctx context.Context, q *playdb.Queries, encounterID string) statblock.Events {
	return sync.OnceValues(func() (statblock.Rows, error) {
		rows, err := q.ListEncounterEvents(ctx, playdb.ListEncounterEventsParams{EncounterID: &encounterID, Limit: logEventLimit})
		return statblock.Rows{N: len(rows), At: func(i int) (string, string, []byte) { return rows[i].ID, rows[i].Kind, rows[i].Payload }}, err
	})
}

// attacksReplaced is how many attacks of an NPC's Multiattack the steps of its turn took the place of
// (combat.AttacksReplaced). events is read for a creature with uneven routines that spent its action, and no other.
func (s *Service) attacksReplaced(ctx context.Context, tx pgx.Tx, campaignID string, who playdb.Combatant, events statblock.Events) (int, error) {
	if who.Kind != kindNPC || !who.ActionUsed {
		return 0, nil
	}
	monster, err := s.monsterKeyIn(ctx, tx, campaignID, who)
	if err != nil || monster == "" {
		return 0, err
	}
	content, err := s.roster.RulesContent(ctx, tx, campaignID)
	if err != nil {
		return 0, err
	}
	plan, ok := content.MonsterPlan(monster)
	if !ok || !combat.UnevenRoutines(plan) {
		return 0, nil
	}
	taken, err := statblock.TakenInTurn(events, who.ID)
	return combat.AttacksReplaced(plan, taken), err
}
