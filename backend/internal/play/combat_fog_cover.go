package play

import (
	"context"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// ---- cover: what a player is told ----

// coverPair is the cover of a target against an attacker, twice: the real one, which
// sets the armor class and the saving throw (and goes only to the master as numbers),
// and the one the player is told, worked out on the terrain they know and the
// creatures they see. On a map without the fog they are the same.
type coverPair struct {
	real, shown coverView
	// restricted says the map gave the real cover and only seenBy (user IDs) would be
	// told the same: the event keeps both so a line is read for each player as they
	// could know it (castHit.CoverRestricted, actionEvent.CoverRestricted).
	restricted bool
	seenBy     []string
}

// hiddenOut is the combatants as the cover counts them for the real roll: all for the
// master, and for a player's attack the ones the master did not hide (a hidden body
// would leak as "cover do mapa").
func hiddenOut(cs []playdb.Combatant, v combatViewer) []playdb.Combatant {
	if v.master {
		return cs
	}
	return slices.DeleteFunc(slices.Clone(cs), func(o playdb.Combatant) bool { return o.Hidden })
}

// coverOf works out the cover for a change inside its transaction. known is the
// terrain the caller's player knows (nil for the master and without the fog).
func (c *combatTx) coverOf(ctx context.Context, v combatViewer, terrain grid.Terrain, known *grid.Terrain, attacker, target playdb.Combatant, cs []playdb.Combatant) (coverPair, error) {
	cp := coverPair{real: coverAgainst(terrain, attacker, target, hiddenOut(cs, v))}
	cp.shown = cp.real
	if c.sight == nil {
		return cp, nil
	}
	if !v.master {
		cp.shown = coverAgainst(planOn(v, terrain, known), attacker, target, coverPool(cs, v))
	}
	if cp.real.degree == grid.CoverNone || cp.real.source != playv1.CoverSource_COVER_SOURCE_MAP {
		return cp, nil
	}
	cp.restricted = true
	for _, u := range c.sight.sight.Users() {
		kt, err := c.sight.knownTerrain(ctx, c.tx, combatViewer{userID: u})
		if err != nil {
			return cp, err
		}
		unseen := c.sight.unseenFor(u, cs)
		pool := slices.DeleteFunc(slices.Clone(cs), func(o playdb.Combatant) bool { return o.Hidden || unseen[o.ID] })
		if got := coverAgainst(planOn(combatViewer{userID: u}, terrain, kt), attacker, target, pool); got.degree == cp.real.degree && got.source == cp.real.source {
			cp.seenBy = append(cp.seenBy, u)
		}
	}
	return cp, nil
}

// coverFor is the cover an event tells the viewer: the master and a map without the
// fog get the real one; a player gets a restricted cover only if they are in
// seenBy, and none otherwise.
func coverFor(v combatViewer, key, source string, restricted bool, seenBy []string) (string, string) {
	if v.master || !restricted || slices.Contains(seenBy, v.userID) {
		return key, source
	}
	return "", ""
}

func (ev actionEvent) coverFor(v combatViewer) (string, string) {
	return coverFor(v, ev.Cover, ev.CoverSource, ev.CoverRestricted, ev.CoverSeenBy)
}

// coverFor is the cover the cast told the viewer for this target; users is the cast's
// CoverUsers.
func (h castHit) coverFor(v combatViewer, users []string) (string, string) {
	seenBy := h.CoverSeenBy
	for i, u := range users {
		if h.CoverSeenMask&(1<<i) != 0 {
			seenBy = append(slices.Clone(seenBy), u)
		}
	}
	return coverFor(v, h.Cover, h.CoverSource, h.CoverRestricted, seenBy)
}

// packCoverSeen replaces, in a cast's hits, the list of users who may read the cover of
// each target by a bit of the event's own list of users: the same few ids would
// otherwise be written again for every target, and ten targets of a table of players
// pass what one event can hold. A hit stays with its list when the table is too big for
// the bits.
func packCoverSeen(ev *actionEvent) {
	for i := range ev.Hits {
		h := &ev.Hits[i]
		var mask uint64
		for _, u := range h.CoverSeenBy {
			j := slices.Index(ev.CoverUsers, u)
			if j < 0 {
				if len(ev.CoverUsers) >= maxCoverUsers {
					mask = 0
					break
				}
				ev.CoverUsers = append(ev.CoverUsers, u)
				j = len(ev.CoverUsers) - 1
			}
			mask |= 1 << j
		}
		if mask != 0 || len(h.CoverSeenBy) == 0 {
			h.CoverSeenMask, h.CoverSeenBy = mask, nil
		}
	}
}

// maxCoverUsers is how many players a cast's hits can name with the bits of a mask.
const maxCoverUsers = 64
