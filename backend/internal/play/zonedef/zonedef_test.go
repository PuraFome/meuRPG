package zonedef

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestATableSpellsZoneSurvivesTheRow(t *testing.T) {
	t.Parallel()
	sp := link.Spell{Key: "spell:x@mesa", AreaShape: string(grid.ShapeSphere), AreaSizeFt: 10, SaveAbility: "dex", Zone: &link.ZoneRule{FollowsCaster: true}}
	d, ok := OfSpell(sp)
	if !ok {
		t.Fatal("the table spell keeps no zone")
	}
	got, ok := FromStored(Stored(sp.Key, d))
	if !ok || got.Shape != d.Shape || got.SizeFt != d.SizeFt || got.Placement != d.Placement || got.Movement != d.Movement || got.Save != d.Save {
		t.Errorf("FromStored = %+v, %v; want %+v", got, ok, d)
	}
	if Stored("spell:web", d) != nil {
		t.Error("an SRD spell's zone is kept in the row")
	}
}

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

func TestZoneDefsNameTheMastersCalls(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{"spell:darkness": "master_light", "spell:fog-cloud": "master_wind", "spell:stinking-cloud": "master_breath"} {
		if !slices.Contains(Defs[key].Notes(true), want) {
			t.Errorf("%s notes = %v, want %s", key, Defs[key].Notes(true), want)
		}
	}
	for key := range map[string]bool{"spell:darkness": true, "spell:fog-cloud": true, "spell:stinking-cloud": true} {
		for _, n := range Defs[key].Notes(false) {
			if strings.HasPrefix(n, "master_") {
				t.Errorf("%s notes for a player = %v, want no master call", key, Defs[key].Notes(false))
			}
		}
	}
	if slices.Contains(Defs["spell:silence"].Notes(true), "master_wind") || len(Defs["spell:silence"].Notes(true)) != 0 {
		t.Errorf("silence notes = %v, want none", Defs["spell:silence"].Notes(true))
	}
}
