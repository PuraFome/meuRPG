package damagesteps

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

func TestSheetModifiersHoldARagesResistanceOnlyInARageWithoutHeavyArmor(t *testing.T) {
	traits := link.Traits{Resistances: []link.Resistance{{Source: "feature:rage", DamageTypes: []string{"damage-type:fire"}, While: rules.ResistanceWhileRage}}}
	for name, tc := range map[string]struct {
		raging, heavy bool
		want          int
	}{"no rage": {want: 0}, "rage": {raging: true, want: 1}, "rage in heavy armor": {raging: true, heavy: true, want: 0}} {
		traits.HeavyArmor = tc.heavy
		if got := len(SheetModifiers(traits, tc.raging)); got != tc.want {
			t.Errorf("%s: %d modifiers, want %d", name, got, tc.want)
		}
	}
}

func TestRebaseWorksTheStepsOutFromTheReducedAmount(t *testing.T) {
	landing := Settle(map[string]int{"damage-type:bludgeoning": 20}, []combat.Modifier{{Kind: combat.StepResistance, Source: "feature:rage", DamageTypes: []string{"damage-type:bludgeoning"}}}, nil, combat.Origin{})
	groups, after := Rebase(landing.Groups, 10)
	if after != 5 || groups[0].Before != 10 || landing.Groups[0].Before != 20 {
		t.Errorf("Rebase = %d from %d (the original keeps %d), want 5 from 10 and 20", after, groups[0].Before, landing.Groups[0].Before)
	}
}

// SRD 5.1, tiefling: resistance to fire. A player who is not the target's reads an applied damage without
// what an effect hidden from them, or for its owner alone, does to it.
func TestForOthersLeavesOutWhatIsKeptFromThem(t *testing.T) {
	const fire = "damage-type:fire"
	race := combat.Modifier{Kind: combat.StepResistance, Source: "trait:hellish-resistance", DamageTypes: []string{fire}}
	immune := combat.Modifier{Kind: combat.StepImmunity, Source: "spell:a", DamageTypes: []string{fire}, Hidden: true}
	resists := combat.Modifier{Kind: combat.StepResistance, Source: "spell:b", DamageTypes: []string{fire}, OwnerOnly: true}
	for name, tc := range map[string]struct {
		mods          []combat.Modifier
		ignored       []string
		applied, read int32
	}{
		"public only":                  {mods: []combat.Modifier{race}, applied: 4, read: 4},
		"a hidden immunity":            {mods: []combat.Modifier{race, immune}, applied: 0, read: 4},
		"an owner-only resistance":     {mods: []combat.Modifier{resists}, applied: 4, read: 9},
		"a public source left out too": {mods: []combat.Modifier{race, immune}, ignored: []string{race.Source}, applied: 0, read: 9},
	} {
		land := Settle(map[string]int{fire: 9}, tc.mods, nil, combat.Origin{})
		if got := Reapply(9, land.Groups, tc.ignored); got != tc.applied {
			t.Errorf("%s: applied = %d, want %d", name, got, tc.applied)
		}
		if got := ForOthers(9, land.Groups, tc.ignored); got != tc.read {
			t.Errorf("%s: ForOthers = %d, want %d", name, got, tc.read)
		}
	}
}
