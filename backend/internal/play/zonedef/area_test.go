package zonedef

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestASphereOnTheCasterAndAPoint(t *testing.T) {
	t.Parallel()
	sp := link.Spell{Key: "spell:x", AreaShape: string(grid.ShapeSphere), AreaSizeFt: 20, RangeKind: rules.RangeRanged, RangeFt: 150}
	if PlacementOf(sp) != playv1.AreaPlacement_AREA_PLACEMENT_POINT || PlacedRangeFt(sp) != 150 || AreaOf(sp).SizeFt != 20 {
		t.Errorf("ranged = %v, %d, %+v", PlacementOf(sp), PlacedRangeFt(sp), AreaOf(sp))
	}
	sp.RangeKind = rules.RangeSelf
	if PlacementOf(sp) != playv1.AreaPlacement_AREA_PLACEMENT_CASTER || PlacedRangeFt(sp) != 0 {
		t.Errorf("self = %v, %d", PlacementOf(sp), PlacedRangeFt(sp))
	}
}
