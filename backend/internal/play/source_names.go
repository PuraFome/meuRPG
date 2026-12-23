package play

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/PuraFome/meuRPG/backend/internal/play/sources"
)

// A roll that a feature changed names the feature in Portuguese next to its content key (Reroll.source_name,
// RerollQuestion.source_name and every treated_as_source_name), so the screen can say "Dado Sortudo da Mesa" for a table
// feature, not only for the SRD ones it knows. The name is added to the answer of an RPC, after every rule of who reads
// what has run (RN-10, RN-20): it follows the key and appears only where the key is already there, which is the roller's
// player and the master. An entry the master retired or switched off has no name (RN-23).

// nameSources fills the names of the keys a response carries, with the names the campaign's content gives.
func (s *Service) nameSources(ctx context.Context, campaignID string, res proto.Message) {
	if campaignID == "" || !sources.CanName(res.ProtoReflect().Descriptor()) {
		return
	}
	var found []sources.Source
	sources.Collect(res.ProtoReflect(), &found)
	fieldOf := func(m protoreflect.Message, n protoreflect.Name) protoreflect.FieldDescriptor {
		return m.Descriptor().Fields().ByName(n)
	}
	var namer func(string) string
	for _, f := range found {
		for _, p := range f.Pairs {
			key := f.Msg.Get(fieldOf(f.Msg, p.Key)).String()
			if key == "" {
				continue
			}
			if namer == nil {
				// Read once, and only for an answer that holds a key. The handler's own content read is inside its closed
				// transaction and not handed on, so this asks the live source, which keeps the built content and reads at most
				// the campaign's revision.
				var err error
				if namer, err = s.roster.SourceNames(ctx, nil, campaignID); err != nil {
					s.logger.WarnContext(ctx, "play: cannot read the content names of the rolls", "error", err)
					return
				}
			}
			f.Msg.Set(fieldOf(f.Msg, p.Name), protoreflect.ValueOfString(namer(key)))
		}
	}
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
