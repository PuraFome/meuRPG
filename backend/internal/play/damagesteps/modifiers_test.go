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
