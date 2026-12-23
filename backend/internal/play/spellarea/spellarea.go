// Package spellarea is how a spell's area of effect is laid on a grid: where its origin may be, its shape and its size, over the
// spell's plain values.
package spellarea

import (
	"math"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PlacementOf says how a spell's area is set on a grid. A sphere or a cylinder is
// centered on a point within range, or on the caster when the spell's range is
// Self; a cone, a line and a cube come out of the caster (range Self) in one of the
// eight directions. Anything else (a wall far away, a cube at a distance, a spell
// with a range of sight or Touch) stays on the caster's list: the SRD gives the
// shape a point of origin the table does not lay out here.
func PlacementOf(sp link.Spell) playv1.AreaPlacement {
	if z, ok := zonedef.OfSpell(sp); ok && LaidAsZone(sp, z) { // a cast that lays its area on the map as a zone: laid out as the zone says
		return z.Placement
	}
	shape := grid.Shape(sp.AreaShape)
	switch shape {
	case grid.ShapeSphere, grid.ShapeCylinder:
		switch sp.RangeKind {
		case rules.RangeSelf:
			return playv1.AreaPlacement_AREA_PLACEMENT_CASTER
		case rules.RangeRanged:
			return playv1.AreaPlacement_AREA_PLACEMENT_POINT
		}
	case grid.ShapeCone, grid.ShapeLine, grid.ShapeCube:
		if sp.RangeKind == rules.RangeSelf {
			return playv1.AreaPlacement_AREA_PLACEMENT_DIRECTION
		}
	}
	return playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED
}

// LaidAsZone says whether the spell's area is the zone's: a cast that lays it on the map, and always a spell that lays a
// wall, whose line is not the one the spell's own data give (the turn options must say it is placed on a point).
func LaidAsZone(sp link.Spell, z zonedef.Def) bool { return sp.ZoneLaid || z.Kind == zonedef.Wall }

// AreaOf is the grid shape of a spell's area.
func AreaOf(sp link.Spell) grid.Area {
	if z, ok := zonedef.OfSpell(sp); ok && LaidAsZone(sp, z) {
		a := z.Area()
		if sp.ZoneSizeFt > 0 {
			a.SizeFt = sp.ZoneSizeFt
		}
		return a
	}
	return grid.Area{Shape: grid.Shape(sp.AreaShape), SizeFt: sp.AreaSizeFt, WidthFt: sp.AreaWidthFt}
}

// PlacedRangeFt is how far the point of origin may be from the caster: the spell's
// range for a point, 0 for the rest.
func PlacedRangeFt(sp link.Spell) int32 {
	if PlacementOf(sp) != playv1.AreaPlacement_AREA_PLACEMENT_POINT {
		return 0
	}
	return int32Of(sp.RangeFt)
}

// CoverCounts says the spell's saving throw is one cover helps with: a Dexterity
// save (SRD 5.1, "Cover": +2 or +5 to AC and Dexterity saving throws), and not one of
// the spells that ignore it (Chama Sagrada).
func CoverCounts(sp link.Spell) bool { return sp.SaveAbility == "dex" && !sp.IgnoresCover }

// SquaresProto lists squares for the API.
func SquaresProto(sq []grid.Square) []*playv1.SpellOrigin {
	out := make([]*playv1.SpellOrigin, len(sq))
	for i, s := range sq {
		out[i] = OriginProto(s)
	}
	return out
}

func OriginProto(s grid.Square) *playv1.SpellOrigin {
	return &playv1.SpellOrigin{Col: int32Of(s.Col), Row: int32Of(s.Row)}
}

// PlacementFor is the placement a combat's mode gives a spell: without a grid the
// caster lists who the spell touches, whatever its shape.
func PlacementFor(sp link.Spell, theatre bool) playv1.AreaPlacement {
	if theatre {
		return playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED
	}
	return PlacementOf(sp)
}

func AreaShapeProto(sp link.Spell, theatre bool) rulesv1.SpellAreaShape {
	if PlacementFor(sp, theatre) == playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED {
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_UNSPECIFIED
	}
	return ShapeProto(AreaOf(sp).Shape)
}

func AreaSizeFor(sp link.Spell, theatre bool) int32 {
	if PlacementFor(sp, theatre) == playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED {
		return 0
	}
	return int32Of(AreaOf(sp).SizeFt)
}

func AreaWidthFor(sp link.Spell, theatre bool) int32 {
	if PlacementFor(sp, theatre) == playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED || AreaOf(sp).Shape != grid.ShapeLine {
		return 0
	}
	return int32Of(sp.AreaWidthFt)
}

func PlacedRangeFor(sp link.Spell, theatre bool) int32 {
	if theatre {
		return 0
	}
	return PlacedRangeFt(sp)
}

// ShapeProto is the API's name of a grid shape.
func ShapeProto(s grid.Shape) rulesv1.SpellAreaShape {
	switch s {
	case grid.ShapeCone:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CONE
	case grid.ShapeCube:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CUBE
	case grid.ShapeCylinder:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CYLINDER
	case grid.ShapeLine:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_LINE
	case grid.ShapeSphere:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_SPHERE
	}
	return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_UNSPECIFIED
}

// int32Of is a distance in feet or a square as an int32, never below 0.
func int32Of(n int) int32 { return int32(min(max(n, 0), math.MaxInt32)) } //nolint:gosec // clamped
