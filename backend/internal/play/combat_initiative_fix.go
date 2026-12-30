package play

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's correction of an initiative in a running combat (#1668).

// CorrectInitiative implements playv1connect.CombatServiceHandler.
func (s *Service) CorrectInitiative(
	context.Context,
	*connect.Request[playv1.CorrectInitiativeRequest],
) (*connect.Response[playv1.CorrectInitiativeResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("correct initiative is not implemented yet"))
}
