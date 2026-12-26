package zonedef

import (
	"math"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PlacementOf says how a spell's area is set on a grid. A sphere or a cylinder is
// centered on a point within range, or on the caster when the spell's range is
// Self; a cone, a line and a cube come out of the caster (range Self) in one of the
// eight directions; one cube at a distance is centered on a point within range.
// Anything else (a wall far away, the cubes of notOneCube, a spell with a range of
// sight or Touch) stays on the caster's list.
func PlacementOf(sp link.Spell) playv1.AreaPlacement {
	if z, ok := OfSpell(sp); ok && laidAsZone(sp, z) { // a cast that lays its area on the map as a zone: laid out as the zone says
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
		if _, listed := notOneCube[sp.Key]; shape == grid.ShapeCube && sp.RangeKind == rules.RangeRanged && !listed {
			return playv1.AreaPlacement_AREA_PLACEMENT_POINT
		}
	}
	return playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED
}

// laidAsZone says whether the spell's area is the zone's: a cast that lays it on the map, and always a spell that lays a
// wall, whose line is not the one the spell's own data give (the turn options must say it is placed on a point).
func laidAsZone(sp link.Spell, z Def) bool { return sp.ZoneLaid || z.Kind == Wall }

// AreaOf is the grid shape of a spell's area.
func AreaOf(sp link.Spell) grid.Area {
	if z, ok := OfSpell(sp); ok && laidAsZone(sp, z) {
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
	return conv.Int32(min(max(sp.RangeFt, 0), math.MaxInt32))
}
