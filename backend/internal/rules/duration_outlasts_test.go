package rules

import (
	"slices"
	"strings"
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
	want := []string{"monster:death-dog#bite", "monster:erinyes#longbow", "monster:otyugh#bite"}
	if !slices.Equal(got, want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
}

// Every SRD action whose failed save gives a condition that lasts past a fight (RN-39), by name, read from the texts.
// The time is the one of the condition the failed save gives: never an immunity's, nor another condition's.
func TestTheActionsWhoseConditionOutlastsAFight(t *testing.T) {
	t.Parallel()
	content, err := LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	got := outlastingActions(content)
	want := []string{
		"adult-brass-dragon#sleep-breath", "ancient-brass-dragon#sleep-breath", "cockatrice#bite", "couatl#bite", "death-dog#bite",
		"drow#hand-crossbow", "dryad#fey-charm", "erinyes#longbow", "otyugh#bite", "pseudodragon#sting", "succubus-incubus#charm",
		"vampire-bat#charm", "vampire-vampire#charm", "young-brass-dragon#sleep-breath",
	}
	if !slices.Equal(got, want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
}

// The end each of these texts gives, where another time or cure stands beside it.
func TestTheTimeIsTheOneOfTheConditionGiven(t *testing.T) {
	t.Parallel()
	content, err := LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	for key, duration := range map[string]string{
		// Restrained until the save of the next turn: the cure is the petrification's.
		"monster:gorgon#petrifying-breath": "",
		// The 24 hours are the immunity's.
		"monster:ghost#possession": "",
		// No time and no cure: it goes with the fight.
		"monster:aboleth#enslave": "",
		// The minutes rolled are those of a save failed by 5.
		"monster:homunculus#bite":                     "1 minute",
		"monster:adult-red-dragon#frightful-presence": "1 minute",
		"monster:mummy#dreadful-glare":                "",
		"monster:succubus-incubus#charm":              "1 day",
		"monster:dryad#fey-charm":                     "24 hours",
		"monster:vampire-vampire#charm":               "24 hours",
	} {
		a, ok := content.MonsterActionPlan(key)
		if !ok || a.Save == nil || a.Save.ConditionKey == "" {
			t.Errorf("%s: no condition of a failed save", key)
			continue
		}
		if a.Save.Duration != duration {
			t.Errorf("%s: duration = %q, want %q", key, a.Save.Duration, duration)
		}
	}
}

// outlastingActions are the actions whose failed save gives a condition that lasts past a fight, sorted.
func outlastingActions(content *Content) (out []string) {
	for key := range content.c.monsters {
		plan, _ := content.MonsterPlan(key)
		for _, a := range plan.Actions {
			if a.Save != nil && a.Save.ConditionKey != "" && a.Save.Outlasts() {
				out = append(out, strings.TrimPrefix(a.Key, "monster:"))
			}
		}
	}
	slices.Sort(out)
	return out
}
