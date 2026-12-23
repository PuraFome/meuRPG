package characters

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
)

// SetPreparedSpells implements charactersv1connect.CharacterServiceHandler.
func (s *Service) SetPreparedSpells(
	ctx context.Context,
	req *connect.Request[charactersv1.SetPreparedSpellsRequest],
) (*connect.Response[charactersv1.SetPreparedSpellsResponse], error) {
	if _, err := authz.RequireCampaignMember(ctx, req.Msg.GetCampaignId()); err != nil {
		return nil, err
	}
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("SetPreparedSpells is not implemented yet"))
}
