package play

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/PuraFome/meuRPG/backend/internal/play/sourcenames"
)

// nameSources fills the names of the keys a response carries (sourcenames), with the names the campaign's content gives.
func (s *Service) nameSources(ctx context.Context, campaignID string, res proto.Message) {
	if campaignID == "" || !sourcenames.CanName(res.ProtoReflect().Descriptor()) {
		return
	}
	sourcenames.Fill(res.ProtoReflect(), func() (func(string) string, bool) {
		// Read once, and only for an answer that holds a key. The handler's own content read is inside its closed
		// transaction and not handed on, so this asks the live source, which keeps the built content and reads at most
		// the campaign's revision.
		namer, err := s.roster.SourceNames(ctx, nil, campaignID)
		if err != nil {
			s.logger.WarnContext(ctx, "play: cannot read the content names of the rolls", "error", err)
		}
		return namer, err == nil
	})
}

// sourceNameInterceptor names the features of the rolls an answer carries.
func sourceNameInterceptor(s *Service) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			res, err := next(ctx, req)
			if err != nil || res == nil {
				return res, err
			}
			if msg, ok := res.Any().(proto.Message); ok {
				s.nameSources(ctx, campaignOf(req.Any()), msg)
			}
			return res, err
		}
	}
}
