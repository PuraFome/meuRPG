// Package spellarea is how a spell's area of effect is laid on a grid: where its origin may be, its shape and its size, over the
// spell's plain values.
package spellarea

import (
	"math"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/apiwords"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PlacedRangeFt is how far the point of origin may be from the caster: the spell's
// range for a point, 0 for the rest.
func PlacedRangeFt(sp link.Spell) int32 {
	if zonedef.PlacementOf(sp) != playv1.AreaPlacement_AREA_PLACEMENT_POINT {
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

// OriginProto is a square as the API says a spell's origin.
func OriginProto(s grid.Square) *playv1.SpellOrigin {
	return &playv1.SpellOrigin{Col: int32Of(s.Col), Row: int32Of(s.Row)}
}

// PlacementFor is the placement a combat's mode gives a spell: without a grid the
// caster lists who the spell touches, whatever its shape.
func PlacementFor(sp link.Spell, theatre bool) playv1.AreaPlacement {
	if theatre {
		return playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED
	}
	return zonedef.PlacementOf(sp)
}

// AreaShapeProto is the shape of the area the screen lays out, UNSPECIFIED when none is laid.
func AreaShapeProto(sp link.Spell, theatre bool) rulesv1.SpellAreaShape {
	if PlacementFor(sp, theatre) == playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED {
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_UNSPECIFIED
	}
	return apiwords.Shape(zonedef.AreaOf(sp).Shape)
}

// AreaSizeFor is the size in feet of the area the screen lays out, 0 when none is.
func AreaSizeFor(sp link.Spell, theatre bool) int32 {
	if PlacementFor(sp, theatre) == playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED {
		return 0
	}
	return int32Of(zonedef.AreaOf(sp).SizeFt)
}

// AreaWidthFor is the width in feet of a line the screen lays out, 0 otherwise.
func AreaWidthFor(sp link.Spell, theatre bool) int32 {
	if PlacementFor(sp, theatre) == playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED || zonedef.AreaOf(sp).Shape != grid.ShapeLine {
		return 0
	}
	return int32Of(sp.AreaWidthFt)
}

// PlacedRangeFor is how far the origin may be placed, 0 without a grid.
func PlacedRangeFor(sp link.Spell, theatre bool) int32 {
	if theatre {
		return 0
	}
	return PlacedRangeFt(sp)
}

// int32Of is a distance in feet or a square as an int32, never below 0.
func int32Of(n int) int32 { return int32(min(max(n, 0), math.MaxInt32)) }
