package play

import (
	"context"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/conversation"
)

// MessagesConfig configures the scene's conversation (conversation.MessagesConfig).
type MessagesConfig = conversation.MessagesConfig

const (
	// MaxMessageLength is the longest line of the conversation, in characters.
	MaxMessageLength = conversation.MaxMessageLength
	// AudioPath is where the audio of a line is served.
	AudioPath = conversation.AudioPath
)

// ListSessionMessages implements playv1connect.PlayServiceHandler.
func (s *Service) ListSessionMessages(
	ctx context.Context,
	req *connect.Request[playv1.ListSessionMessagesRequest],
) (*connect.Response[playv1.ListSessionMessagesResponse], error) {
	return s.conversation.ListSessionMessages(ctx, req)
}

// SendSessionMessage implements playv1connect.PlayServiceHandler.
func (s *Service) SendSessionMessage(
	ctx context.Context,
	req *connect.Request[playv1.SendSessionMessageRequest],
) (*connect.Response[playv1.SendSessionMessageResponse], error) {
	return s.conversation.SendSessionMessage(ctx, req)
}

// SignalMasterTyping implements playv1connect.PlayServiceHandler.
func (s *Service) SignalMasterTyping(
	ctx context.Context,
	req *connect.Request[playv1.SignalMasterTypingRequest],
) (*connect.Response[playv1.SignalMasterTypingResponse], error) {
	return s.conversation.SignalMasterTyping(ctx, req)
}

// ImageInConversation implements maps.LiveSession (conversation.Service.ImageInConversation).
func (s *Service) ImageInConversation(ctx context.Context, campaignID, userID, imageID string) (bool, error) {
	return s.conversation.ImageInConversation(ctx, campaignID, userID, imageID)
}
