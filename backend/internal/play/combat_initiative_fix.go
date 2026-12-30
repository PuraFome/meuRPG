package play

import (
	"context"
	"errors"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The master corrects an initiative in a running combat (#1668).

// correctedOrder is the combat after the master corrects the total of id, and whether the total waits for the round.
func correctedOrder(cs []playdb.Combatant, id string, total int32) (after []playdb.Combatant, waits bool) {
	after = slices.Clone(cs)
	for i := range after {
		if after[i].ID == id {
			after[i].Initiative = &total
		}
	}
	return orderCombatants(after), false
}

// nextRound is the order of the next round: the waiting totals in force.
func nextRound(cs []playdb.Combatant) []playdb.Combatant { return cs }

// CorrectInitiative implements playv1connect.CombatServiceHandler.
func (s *Service) CorrectInitiative(
	context.Context,
	*connect.Request[playv1.CorrectInitiativeRequest],
) (*connect.Response[playv1.CorrectInitiativeResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("not written yet"))
}
