package characters

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
)

// SetPreparedSpells implements charactersv1connect.CharacterServiceHandler.
func (s *Service) SetPreparedSpells(
	context.Context,
	*connect.Request[charactersv1.SetPreparedSpellsRequest],
) (*connect.Response[charactersv1.SetPreparedSpellsResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("SetPreparedSpells is not implemented yet"))
}
