package zonedef

import (
	"maps"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

const (
	onPoint   = playv1.AreaPlacement_AREA_PLACEMENT_POINT
	onTheList = playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED
)

// cubeSpellsOfTheSRD are the SRD spells whose area is a cube, each as the content gives it.
func cubeSpellsOfTheSRD(t *testing.T) []link.Spell {
	t.Helper()
	content, err := rules.LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	var out []link.Spell
	for _, e := range content.Catalog().Spells {
		d, ok := content.SpellDetails(e.Key)
		if !ok || d.Target.Kind != rules.TargetArea || d.Target.Shape != string(grid.ShapeCube) {
			continue
		}
		out = append(out, link.Spell{Key: e.Key, AreaShape: d.Target.Shape, AreaSizeFt: d.Target.SizeFt, RangeKind: d.Range.Kind, RangeFt: d.Range.DistanceFt})
	}
	return out
}

// Every SRD spell with a cube, so that a new one shows itself.
func TestEachSpellWithACubeHasItsPlacement(t *testing.T) {
	t.Parallel()
	want := map[string]playv1.AreaPlacement{
		"spell:alarm": onPoint, "spell:black-tentacles": onPoint,
		"spell:create-or-destroy-water": onPoint, "spell:entangle": onPoint, "spell:faerie-fire": onPoint,
		"spell:forcecage": onPoint, "spell:grease": onPoint, "spell:hallucinatory-terrain": onPoint,
		"spell:hypnotic-pattern": onPoint, "spell:private-sanctum": onPoint, "spell:programmed-illusion": onPoint,
		"spell:silent-image": onPoint, "spell:web": onPoint,
		// Not one area that reaches everybody inside.
		"spell:antipathy-sympathy": onTheList, "spell:conjure-elemental": onTheList, "spell:control-water": onTheList, "spell:creation": onTheList,
		"spell:fire-storm": onTheList, "spell:teleport": onTheList,
		// Another reach.
		"spell:forbiddance": onTheList, "spell:guards-and-wards": onTheList, "spell:mirage-arcane": onTheList, "spell:symbol": onTheList,
		"spell:thunderwave": playv1.AreaPlacement_AREA_PLACEMENT_DIRECTION,
	}
	got := map[string]playv1.AreaPlacement{}
	for _, sp := range cubeSpellsOfTheSRD(t) {
		got[sp.Key] = PlacementOf(sp)
	}
	if !maps.Equal(got, want) {
		t.Errorf("placements of the cubes = %v, want %v", got, want)
	}
}

func TestATablesOwnCubeAtADistanceIsPlacedAsASphereIs(t *testing.T) {
	t.Parallel()
	sp := link.Spell{Key: "spell:of-the-table@mesa", AreaShape: string(grid.ShapeCube), AreaSizeFt: 15, RangeKind: rules.RangeRanged, RangeFt: 60}
	if PlacementOf(sp) != onPoint || PlacedRangeFt(sp) != 60 || AreaOf(sp).Shape != grid.ShapeCube {
		t.Errorf("a cube at a distance = %v, %d, %+v", PlacementOf(sp), PlacedRangeFt(sp), AreaOf(sp))
	}
	sp.RangeKind = rules.RangeTouch
	if PlacementOf(sp) != onTheList {
		t.Errorf("a cube by touch = %v", PlacementOf(sp))
	}
}
