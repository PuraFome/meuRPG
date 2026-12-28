package rules

import (
	"slices"
	"testing"
)

func TestOutlasts(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		// The SRD's monsters, then the traps.
		"1 minute": false, "5 minutes": true, "10 minutes": true, "1 hour": true, "24 hours": true, "": false,
		"1 minuto": false, "10 minutos": true, "1 hora": true, "2 horas": true, "1 dia": true, "30 dias": true,
		"por 1 hora": true, "0 horas": false, "até se soltar": false, "até ser dissipada": false, "até ser curado": true,
		"até a doença ser curada": true, "until cured": true, "until it is cured": true, "until the curse is removed": true,
	} {
		if got := Outlasts(text); got != want {
			t.Errorf("Outlasts(%q) = %v, want %v", text, got, want)
		}
	}
}

// The SRD actions whose failed save gives a condition that only a cure ends.
func TestTheActionsWhoseConditionOnlyACureEnds(t *testing.T) {
	t.Parallel()
	content, err := LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for key := range content.c.monsters {
		plan, ok := content.MonsterPlan(key)
		if !ok {
			continue
		}
		for _, a := range plan.Actions {
			if a.Save != nil && a.Save.ConditionKey != "" && a.Save.UntilCured {
				got = append(got, a.Key)
			}
		}
	}
	slices.Sort(got)
	want := []string{"monster:death-dog#bite", "monster:erinyes#longbow", "monster:gorgon#petrifying-breath", "monster:otyugh#bite"}
	if !slices.Equal(got, want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
}
