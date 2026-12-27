// Package conversation is the scene's conversation (MR-051, RN-36): the lines of a game session, who reads each one, their voice and
// the master's typing hint. It takes from play what seam.Play gives, and serves the calls of PlayService that play passes on.
package conversation

import (
	"log/slog"
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seam"
)

// Service is the conversation.
type Service struct {
	seam.Play
	queries *playdb.Queries
	logger  *slog.Logger
	now     func() time.Time
	roster  seam.Roster
	maps    seam.Images
	msgs    *MessageDeps
}

// New returns the conversation of play, with its state msgs.
func New(play seam.Play, msgs *MessageDeps) *Service {
	return &Service{
		Play:    play,
		queries: play.Queries(),
		logger:  play.Logger(),
		now:     play.Now,
		roster:  play.Roster(),
		maps:    play.Images(),
		msgs:    msgs,
	}
}
