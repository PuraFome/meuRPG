package apiwords

import (
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// SunTrait is the sunlight trait the stat block of a monster has, none for a key that is not one.
func SunTrait(content *rules.Content, monsterKey string) playv1.SunlightTrait {
	d, ok := content.MonsterDerived(monsterKey)
	if !ok {
		return playv1.SunlightTrait_SUNLIGHT_TRAIT_UNSPECIFIED
	}
	for _, f := range d.Features {
		switch {
		case strings.HasSuffix(f.Key, "#sunlight-weakness"):
			return playv1.SunlightTrait_SUNLIGHT_TRAIT_WEAKNESS
		case strings.HasSuffix(f.Key, "#sunlight-sensitivity"):
			return playv1.SunlightTrait_SUNLIGHT_TRAIT_SENSITIVITY
		}
	}
	return playv1.SunlightTrait_SUNLIGHT_TRAIT_UNSPECIFIED
}

// MoveRefusal is why a move to the square cannot be made: too costly unless something
// stops it, and then an enemy, an occupant or a wall.
func MoveRefusal(mv grid.Move, occ grid.OccupantMap, sq grid.Square) playv1.MoveRefusal {
	switch {
	case mv.Blocked && mv.By == grid.StopOccupied:
		if _, here := occ.At(sq); here {
			return playv1.MoveRefusal_MOVE_REFUSAL_OCCUPIED
		}
		return playv1.MoveRefusal_MOVE_REFUSAL_ENEMY
	case mv.Blocked:
		return playv1.MoveRefusal_MOVE_REFUSAL_WALL
	}
	return playv1.MoveRefusal_MOVE_REFUSAL_TOO_COSTLY
}
