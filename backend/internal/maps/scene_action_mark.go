package maps

import (
	"errors"

	"connectrpc.com/connect"

	"github.com/PuraFome/meuRPG/backend/internal/maps/mapsdb"
)

// The mark "Pela audição ou pelo olfato" of a scene action: a Wisdom (Perception) check that does not rely on sight, so
// the light where the character stands does not count. No other check has it.

const perceptionKey = "skill:perception"

// checkMark refuses the mark on any check but Perception.
func checkMark(key string, notBySight bool) error {
	if notBySight && key != perceptionKey {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("only a skill:perception check can be marked as not relying on sight"))
	}
	return nil
}

// applyMark sets the mark of an edited action: what the edit says, else as it was. A new key other than Perception
// clears it.
func (e actionEdit) applyMark(params *mapsdb.UpdateSceneActionParams) error {
	if e.notBySight != nil {
		if err := checkMark(params.Key, *e.notBySight); err != nil {
			return err
		}
		params.NotBySight = *e.notBySight
	}
	params.NotBySight = params.NotBySight && params.Key == perceptionKey
	return nil
}
