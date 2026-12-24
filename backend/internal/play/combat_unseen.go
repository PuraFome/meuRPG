package play

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/sight"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// haze is what the combat's zones put in the way of sight on a map without fog; the fog map's own sight counts them.
func (e eyes) haze() sight.Haze {
	var clouds, dark []grid.Square
	for _, z := range e.zones {
		switch z.def.Sight {
		case zonedef.SightNone:
		case zonedef.SightDark:
			dark = append(dark, z.squares...)
		default:
			clouds = append(clouds, z.squares...)
		}
	}
	return sight.NewHaze(e.board, clouds, dark)
}

// lost says that the light, a cloud or a magical Darkness alone keeps the observer from the subject. A blinded observer,
// an invisible subject and a hider not noticed are each a source of the roll already.
func (v view) lost() bool {
	return !v.Blinded && !v.Unnoticed && (!v.Invisible || v.Outlined) && !v.sees()
}

// lostTo says the roll counts what the pair of the attack found lost to the observer: never between creatures of one
// side, and not for a player's character on a fog map, which unseen answers from its player's sight.
func (f modeFacts) lostTo(observer, subject playdb.Combatant, lost bool) bool {
	return lost && observer.Side != subject.Side && (f.sight == nil || observer.Kind != kindPlayer)
}

// unseenSides says of the attacker and of the target whether the other cannot see it.
func (f modeFacts) unseenSides(attacker, target playdb.Combatant) (attackerUnseen, targetUnseen bool) {
	return f.unseen(target, attacker) || f.lostTo(target, attacker, f.seen.AttackerOutOfSight),
		f.unseen(attacker, target) || f.lostTo(attacker, target, f.seen.TargetOutOfSight)
}

// expectedSight is what of the pair a reader expects with nobody's senses read: what a player's own character does not
// see. What a creature does not see rests on its senses, and a player reads it as "Outra fonte" (RN-10).
func expectedSight(seen sight.Pair, attacker, target playdb.Combatant) sight.Pair {
	return sight.Pair{
		TargetOutOfSight:   seen.TargetOutOfSight && attacker.Kind == kindPlayer,
		AttackerOutOfSight: seen.AttackerOutOfSight && target.Kind == kindPlayer,
	}
}
