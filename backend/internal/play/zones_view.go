package play

import (
	"math"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/apiwords"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/play/spellarea"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The areas spells keep on the map, as a viewer reads them (Encounter.zones). A player gets the zone
// of a caster they see and no other: the zone of a hidden caster is the master's, who reads it marked
// as such, and nothing of it reaches a player (RN-10). The squares are the zone's own; the map draws them.

// zonesView lists the zones the viewer reads, oldest first.
func (d *encounterData) zonesView(v combatViewer, names func(string) string) []*playv1.SpellZone {
	if d.enc.Status != statusActive {
		return nil
	}
	var out []*playv1.SpellZone
	for _, z := range d.zones {
		owner, ok := readsZone(z, d.cs, v)
		if !ok {
			continue
		}
		view := z.view(owner, d.enc.Round, names)
		if v.master || v.owns(owner) {
			z.addDetails(view, names, d, owner, v.master)
			z.addMove(view, d.enc, owner)
		} else {
			view.DetailsHidden, view.RoundsLeft = true, 0
			if !z.onlySeen(view, v) {
				continue
			}
		}
		pool := coverPool(d.cs, v)
		view.OccupantIds = z.occupantsFor(boardOf(d.enc), d.cs, v)
		view.NearIds = seenAmong(pool, v, func(o playdb.Combatant) bool { return z.near(pool, o) })
		out = append(out, view)
	}
	return out
}

// readsZone is the one rule of who reads a zone: a viewer who sees its caster, which it also answers.
func readsZone(z *zone, cs []playdb.Combatant, v combatViewer) (playdb.Combatant, bool) {
	owner, ok := combatantByID(cs, z.row.OwnerID)
	return owner, ok && v.sees(owner)
}

// onlySeen cuts the squares of a zone the viewer reads to the ones they see now, never the ones they remember
// (RN-10): on a map with the fog of war a player does not read where a cloud or a wall lies in the dark. It says
// whether anything is left to send. The master, the caster's own player and a map without the fog read it whole.
func (z *zone) onlySeen(view *playv1.SpellZone, v combatViewer) bool {
	if v.sight == nil {
		return true
	}
	seen := func(sq grid.Square) bool { return v.sight.sight.Sees(v.userID, sq) }
	// The edge of a zone that blocks sight is read too; the squares behind it are not.
	own := func(sq grid.Square) bool {
		return seen(sq) || (z.def.Sight != zonedef.SightNone && space.Faces(sq, z.has, seen))
	}
	kept := slices.DeleteFunc(slices.Clone(z.squares), func(sq grid.Square) bool { return !own(sq) })
	if len(kept) == 0 {
		return false
	}
	view.Squares = spellarea.SquaresProto(kept)
	if !own(z.origin()) {
		view.Origin = spellarea.OriginProto(kept[0]) // a square the viewer reads, so the answer holds nothing of the unseen ones
	}
	view.BurningSquares = spellarea.SquaresProto(slices.DeleteFunc(z.burning(), func(sq grid.Square) bool { return !seen(sq) }))
	view.NearSquares = z.nearSquares(seen)
	if z.wall != nil && len(view.BurningSquares) == 0 {
		view.WallSide = playv1.WallSide_WALL_SIDE_UNSPECIFIED // no side is told before a burning square is in sight
	}
	if z.wall != nil && !z.wall.Ring && len(kept) < len(z.squares) {
		view.SizeFt = clamp32(grid.RangeFt(kept[0], kept[len(kept)-1])+grid.FeetPerSquare, 0, math.MaxInt32) // the length read, not the wall's
	}
	return true
}

// nearSquares are the squares near an area that asks who is near it, the ones keep takes; none for any other area.
func (z *zone) nearSquares(keep func(grid.Square) bool) []*playv1.SpellOrigin {
	if z.def.NearFt == 0 {
		return nil
	}
	return spellarea.SquaresProto(slices.DeleteFunc(slices.Clone(z.laid), func(sq grid.Square) bool { return !keep(sq) }))
}

// occupantsFor are the creatures inside the area now, as the zone asks it (holds), that the viewer sees. A rider whose
// mount the viewer does not see is its own square (RN-10).
func (z *zone) occupantsFor(board grid.Grid, cs []playdb.Combatant, v combatViewer) []string {
	pool := coverPool(cs, v)
	return seenAmong(pool, v, func(o playdb.Combatant) bool { return z.holds(board, pool, o) })
}

// seenAmong are the creatures standing that are where asked and that the viewer sees: the one filter of who a viewer
// reads in an area.
func seenAmong(cs []playdb.Combatant, v combatViewer, is func(playdb.Combatant) bool) []string {
	var out []string
	for _, o := range cs {
		if !o.Defeated && v.sees(o) && is(o) {
			out = append(out, o.ID)
		}
	}
	return out
}

// addAsked adds what the master alone reads: who the zone spares and who it has already asked on the turn that runs.
func (z *zone) addAsked(out *playv1.SpellZone, cs []playdb.Combatant, owner playdb.Combatant, mark string) {
	for _, o := range cs {
		if z.spares(owner, o) {
			out.SparedIds = append(out.SparedIds, o.ID)
		}
		if z.hitOn(o.ID, mark) {
			out.CaughtIds = append(out.CaughtIds, o.ID)
		}
	}
}

// view is the zone as the API tells it to anyone who sees its caster: the name, the shape, the squares, the
// concentration and how it moves.
func (z *zone) view(owner playdb.Combatant, round int32, names func(string) string) *playv1.SpellZone {
	shape, size := z.def.Shape, z.sizeFt()
	if z.wall != nil {
		shape, size = z.wall.Shape() // the wall the caster laid, not the spell's largest
	}
	out := &playv1.SpellZone{
		Id: z.row.ID, SpellKey: z.row.SpellKey, OwnerCombatantId: owner.ID, OwnerLabel: owner.Label,
		Shape: apiwords.Shape(shape), SizeFt: clamp32(size, 0, math.MaxInt32),
		Origin: spellarea.OriginProto(z.origin()), Squares: spellarea.SquaresProto(z.squares),
		Concentration: z.row.Concentration, RoundsLeft: zonedef.RoundsLeft(z.row.EndsRound, round), Movement: z.def.Movement,
		Visibility:  playv1.SpellZoneVisibility_SPELL_ZONE_VISIBILITY_EVERYONE,
		NearSquares: z.nearSquares(func(grid.Square) bool { return true }),
	}
	if z.members != nil {
		out.Origin, out.Squares = nil, nil // no square without a map
	}
	if z.wall != nil {
		out.WallSide, out.BurningSquares = z.wall.Side, spellarea.SquaresProto(z.burning())
	}
	if names != nil {
		out.SpellNamePt = names(z.row.SpellKey)
	}
	if owner.Hidden {
		out.Visibility = playv1.SpellZoneVisibility_SPELL_ZONE_VISIBILITY_MASTER_ONLY
	}
	return out
}

// addDetails adds the numbers of the spell: the master's, and the caster's own player's.
func (z *zone) addDetails(out *playv1.SpellZone, names func(string) string, d *encounterData, owner playdb.Combatant, master bool) {
	if master {
		z.addAsked(out, d.cs, owner, turnMark(d.enc.Round, conv.OrZero(d.enc.CurrentCombatantID)))
	}
	out.SaveAbility, out.DamageDice, out.DamageTypeKey = z.row.SaveAbility, z.row.DamageDice, z.row.DamageType
	if z.row.SaveAbility != "" {
		out.SaveDc = new(z.row.SaveDc)
		out.HalfOnSave = z.row.DamageDice != ""
	}
	if z.def.Movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_DRIFTS {
		out.MovesPerTurnFt = zonedef.DriftFt
	}
	out.Notes = z.def.Notes(master)
	if names != nil {
		if z.row.SaveAbility != "" {
			out.SaveAbilityNamePt = names("ability:" + z.row.SaveAbility)
		}
		if z.row.DamageType != "" {
			out.DamageTypeNamePt = names(z.row.DamageType)
		}
	}
}

// addMove adds what the master and the caster's own player read of the move by hand: when the area catches, how far one
// move takes it, whether the caster may make it now and what stops it.
func (z *zone) addMove(out *playv1.SpellZone, enc playdb.Encounter, owner playdb.Combatant) {
	out.Catches = z.def.CatchKeys()
	if z.def.MoveRangeFt == 0 {
		return
	}
	out.MoveRangeFt = clamp32(z.def.MoveRangeFt, 0, math.MaxInt32)
	out.MoveOffered = !owner.Defeated && actsNow(enc, owner)
	if used, reason := zonemove.Cost(z.def, owner.ActionUsed, owner.BonusActionUsed); out.MoveOffered && used {
		out.MoveBlocked = reason
	}
}
