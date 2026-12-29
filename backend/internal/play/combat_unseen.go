package play

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/sight"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// hazed is the eyes with what the combat's zones put in the way of sight on a map without fog, built once for each read of
// the combat: with every zone, and with only the zones a player reads (readsZone, as they are sent to them). A fog map's
// own sight counts its zones.
func (e eyes) hazed() eyes {
	if e.fog != nil {
		return e
	}
	e.haze = e.hazeOf(e.zones)
	e.shownHaze = e.haze
	read := slices.DeleteFunc(slices.Clone(e.zones), func(z *zone) bool {
		_, ok := readsZone(z, e.all, viewerOf(authz.Membership{}))
		return !ok
	})
	if len(read) < len(e.zones) {
		e.shownHaze = e.hazeOf(read)
	}
	return e
}

// hazeOf is what these zones put in the way of sight: the clouds and the magical darkness.
func (e eyes) hazeOf(zones []*zone) sight.Haze {
	var clouds, dark []grid.Square
	for _, z := range zones {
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

// lostToShown says what a player reads of the combat also keeps the observer from the subject. It is asked of one that is
// lost to the observer already: on a fog map what the player reads is what counted.
func (e eyes) lostToShown(obs, subj playdb.Combatant, senses link.Senses) bool {
	if e.fog != nil {
		return true
	}
	e.haze = e.shownHaze
	return e.look(obs, subj, senses).lost()
}

// byHand is the eyes of an opportunity attack the master offers by hand: he says who left whose reach, so no light,
// cloud or Darkness is in its way, on any map.
func (e eyes) byHand() eyes {
	e.fog, e.haze = nil, nil
	return e
}

// lost says that the map alone keeps the observer from the subject: its light, walls, clouds and magical Darkness on a
// fog map, clouds and Darkness on one without fog. A blinded observer,
// an invisible subject and a hider not noticed are each a source of the roll already.
func (v view) lost() bool {
	return !v.Blinded && !v.Unnoticed && (!v.Invisible || v.Outlined) && !v.sees()
}

// playersSight says unseen answers for this pair from the fog map's sight of the observer's player: a fog map, a player's
// character that has a player, and an NPC.
func (f modeFacts) playersSight(observer, subject playdb.Combatant) bool {
	return f.sight != nil && observer.Kind == kindPlayer && observer.UserID != nil && subject.Kind == kindNPC
}

// lostTo says the roll counts what the pair of the attack found lost to the observer: never between creatures of one
// side, and not where unseen answers from a player's sight.
func (f modeFacts) lostTo(observer, subject playdb.Combatant, lost bool) bool {
	return lost && observer.Side != subject.Side && !f.playersSight(observer, subject)
}

// unseenSides says of the attacker and of the target whether the other cannot see it.
func (f modeFacts) unseenSides(attacker, target playdb.Combatant) (attackerUnseen, targetUnseen bool) {
	return f.unseen(target, attacker) || f.lostTo(target, attacker, f.seen.AttackerOutOfSight),
		f.unseen(attacker, target) || f.lostTo(attacker, target, f.seen.TargetOutOfSight)
}

// expectedSight is what of the pair a reader expects with nobody's senses read: what a player's own character does not
// see by what the player reads of the map. What a creature does not see rests on its senses, and what a zone the player
// does not read keeps from sight, the player reads as "Outra fonte" (RN-10).
func expectedSight(seen sight.Pair, attacker, target playdb.Combatant) sight.Pair {
	return sight.Pair{
		TargetOutOfSight:   seen.TargetOutOfShownSight && attacker.Kind == kindPlayer,
		AttackerOutOfSight: seen.AttackerOutOfShownSight && target.Kind == kindPlayer,
	}
}

// foeNear says c is a creature hostile to the attacker, not incapacitated, within 5 ft of it in pool.
func (f modeFacts) foeNear(pool []playdb.Combatant, attacker, c playdb.Combatant) bool {
	return c.ID != attacker.ID && c.Side != attacker.Side && fighting(c) && f.near(pool, c, attacker)
}

// withFoes is the facts with the pair of the attacker and each enemy beside it, so that each is asked what it sees.
func (f modeFacts) withFoes(attacker playdb.Combatant, pairs *sight.Book[playdb.Combatant, sight.Pair]) modeFacts {
	f.foes = map[string]sight.Pair{}
	for _, c := range f.cs {
		if f.foeNear(f.cs, attacker, c) {
			f.foes[c.ID] = pairs.Of(c.ID, c)
		}
	}
	return f
}

// expectedFoes is expectedSight for each enemy beside the attacker.
func (f modeFacts) expectedFoes(attacker playdb.Combatant) map[string]sight.Pair {
	out := map[string]sight.Pair{}
	for _, c := range f.cs {
		if pair, ok := f.foes[c.ID]; ok {
			out[c.ID] = expectedSight(pair, attacker, c)
		}
	}
	return out
}

// seesShooter says the enemy beside the attacker sees it, as the pair of an attack on that enemy would have it: by a
// hide, the fog, what its own senses lose and, without a sense that says otherwise, its blindness and the attacker's
// invisibility. An enemy with no pair of its own is the target of the roll, whose pair is seen: the distance said
// without a map put it beside.
func (f modeFacts) seesShooter(enemy, attacker playdb.Combatant) bool {
	if pair, ok := f.foes[enemy.ID]; ok {
		f.seen = pair
	}
	if unseen, _ := f.unseenSides(attacker, enemy); unseen {
		return false
	}
	shows := !slices.Contains(attacker.Conditions, "condition:invisible") || hasEffect(f.states, attacker.ID, "spell:faerie-fire")
	return f.seen.AttackerPerceived || (shows && !slices.Contains(enemy.Conditions, "condition:blinded"))
}
