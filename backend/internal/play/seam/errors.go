package seam

import (
	"errors"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// ErrNoOpenSession is the live session's failed_precondition: the campaign
// has no open session.
func ErrNoOpenSession() error {
	return ErrReason(connect.CodeFailedPrecondition, playv1.GameSessionBlockedReason_GAME_SESSION_BLOCKED_REASON_NO_OPEN_SESSION,
		"the campaign has no open game session")
}

// ErrReason is an error of the code with the GameSessionBlocked detail.
func ErrReason(code connect.Code, reason playv1.GameSessionBlockedReason, msg string) error {
	err := connect.NewError(code, errors.New(msg))
	if detail, detailErr := connect.NewErrorDetail(&playv1.GameSessionBlocked{Reason: reason}); detailErr == nil {
		err.AddDetail(detail)
	}
	return err
}

// ErrSessionNotFound is the answer for a session that is not in the
// campaign.
func ErrSessionNotFound() error {
	return connect.NewError(connect.CodeNotFound, errors.New("game session not found"))
}

// ErrCharacterNotFound is the answer for a character that is not in the campaign.
func ErrCharacterNotFound() error {
	return connect.NewError(connect.CodeNotFound, errors.New("character not found"))
}
