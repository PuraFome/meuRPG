package play

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// SetSpellZoneMembers implements playv1connect.CombatServiceHandler. It answers unimplemented.
func (s *Service) SetSpellZoneMembers(
	context.Context,
	*connect.Request[playv1.SetSpellZoneMembersRequest],
) (*connect.Response[playv1.SetSpellZoneMembersResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("SetSpellZoneMembers is not implemented"))
}
