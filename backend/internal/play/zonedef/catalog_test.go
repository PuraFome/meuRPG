package zonedef

import (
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
