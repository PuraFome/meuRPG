package zonedef

import (
	"slices"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestEachDefinitionIsFoundBySpell(t *testing.T) {
	t.Parallel()
	for key, want := range Defs {
		if got, ok := Of(key); !ok || got != want {
			t.Errorf("Of(%s) = %v, %v; want the row of the table", key, got, ok)
		}
		if got, ok := OfSpell(link.Spell{Key: key}); !ok || got != want {
			t.Errorf("OfSpell(%s) = %v, %v; want the row of the table", key, got, ok)
		}
		if raw := Stored(key, want); raw != nil {
			t.Errorf("Stored(%s) = %s, want nothing: the table is its truth", key, raw)
		}
	}
	if _, ok := OfSpell(link.Spell{Key: "spell:of-the-table"}); ok {
		t.Error("a spell with no zone rule keeps a zone")
	}
}

func TestATableZoneIsFoundByItsRuleAndReadBackEqual(t *testing.T) {
	t.Parallel()
	for _, rule := range []link.ZoneRule{
		{Trigger: rules.ZoneStartOfTurn},
		{Trigger: rules.ZoneFirstEntry, FollowsCaster: true},
	} {
		want, ok := OfSpell(link.Spell{
			Key: "spell:of-the-table", AreaShape: string(grid.ShapeSphere), AreaSizeFt: 15,
			SaveAbility: "dex", SpreadsAroundCorners: true, Zone: &rule,
		})
		if !ok || want.SizeFt != 15 || want.OnStart == want.OnEnter {
			t.Fatalf("OfSpell(%+v) = %v, %v; want the zone of the rule", rule, want, ok)
		}
		got, ok := FromStored(Stored("spell:of-the-table", want))
		if !ok || got != want {
			t.Errorf("FromStored(Stored(%+v)) = %v, %v; want %v", rule, got, ok, want)
		}
	}
}

func TestASpellIsLaidOutAsItsZone(t *testing.T) {
	t.Parallel()
	plain := link.Spell{Key: "spell:of-the-table", Level: 1, AreaSizeFt: 15}
	if got := AsZone(plain, 3); got.ZoneLaid || got.ZoneSizeFt != 0 {
		t.Errorf("AsZone of a spell with no zone = %+v, want it unchanged", got)
	}
	fog := AsZone(link.Spell{Key: "spell:fog-cloud", Level: 1}, 3)
	if !fog.ZoneLaid || fog.ZoneSizeFt != 60 {
		t.Errorf("Fog Cloud at slot 3 = laid %v, size %d; want laid, 60", fog.ZoneLaid, fog.ZoneSizeFt)
	}
	table := plain
	table.AreaShape, table.Zone = string(grid.ShapeCube), &link.ZoneRule{Trigger: rules.ZoneStartOfTurn}
	if got := AsZone(table, 3); !got.ZoneLaid || got.ZoneSizeFt != 0 || got.AreaSizeFt != 15 {
		t.Errorf("Laid of a table zone = %+v, want laid with its own size", got)
	}
}

// The master's calls ride the zone's notes (the web shows them on the master's card alone, RN-37).
func TestZoneDefsNameTheMastersCalls(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{
		"spell:darkness": "master_light", "spell:fog-cloud": "master_wind", "spell:stinking-cloud": "master_breath",
		"spell:moonbeam": "master_moonlight", "spell:web": "master_webs",
	} {
		if !slices.Contains(Defs[key].Notes(true), want) {
			t.Errorf("%s notes = %v, want %s", key, Defs[key].Notes(true), want)
		}
	}
	for key := range map[string]bool{"spell:darkness": true, "spell:fog-cloud": true, "spell:stinking-cloud": true, "spell:moonbeam": true, "spell:web": true} {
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

func TestTheCastOfAZoneHitsNobodyUnlessItCatchesAtTheCast(t *testing.T) {
	t.Parallel()
	hits := []string{"spell:web", "spell:grease", "spell:entangle", "spell:wall-of-fire"}
	for key := range Defs {
		if keeps, none := CastOf(link.Spell{Key: key}); !keeps || none == slices.Contains(hits, key) {
			t.Errorf("CastOf(%s) = %v, %v", key, keeps, none)
		}
	}
	table := link.Spell{Key: "spell:of-the-table", AreaShape: string(grid.ShapeSphere), Zone: &link.ZoneRule{Trigger: rules.ZoneStartOfTurn}}
	if keeps, none := CastOf(table); !keeps || !none {
		t.Errorf("CastOf(table zone) = %v, %v; want a zone whose cast hits nobody", keeps, none)
	}
	if keeps, none := CastOf(link.Spell{Key: "spell:of-the-table"}); keeps || none {
		t.Errorf("CastOf(no zone) = %v, %v; want neither", keeps, none)
	}
}
