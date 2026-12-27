// Package conversation is the scene's conversation (MR-051, RN-36): the lines of a game session, who reads each one, their voice and
// the master's typing hint. It takes from play what seam.Play gives, and serves the calls of PlayService that play passes on.
package conversation

import (
	"log/slog"

	"github.com/PuraFome/meuRPG/backend/internal/play/seam"
)

// Service is the conversation.
type Service struct {
	seam.Play
	logger *slog.Logger
	msgs   *MessageDeps
}

// New returns the conversation of play, with its state msgs.
func New(play seam.Play, msgs *MessageDeps) *Service {
	return &Service{
		Play:   play,
		logger: play.Logger(),
		msgs:   msgs,
	}
}
