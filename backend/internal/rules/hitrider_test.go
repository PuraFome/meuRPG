package rules

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// The hit_rider effect: a push or a pull a hit offers. The names are invented, but for the SRD's Repelling
// Blast. The effects and the riders are read through JSON, as the content and the sheet store them.

// riderSheet is what the sheet says of one rider.
type riderSheet struct {
	Key, NamePT            string
	Table                  bool
	Line                   string
	ForcedMove             string
	ForcedMoveFt           int
	Frequency, SaveAbility string
	SaveDC                 int
	TextPT                 string
	EffectKey              string
}

func ridersOf(t *testing.T, d Derived) []riderSheet {
	t.Helper()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ HitRiders []riderSheet }
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out.HitRiders
}

// effectsFromJSON reads effects as the stored content writes them.
func effectsFromJSON(t *testing.T, raw ...string) []Effect {
	t.Helper()
	out := make([]Effect, len(raw))
	for i, r := range raw {
		if err := json.Unmarshal([]byte(r), &out[i]); err != nil {
			t.Fatalf("%s: %v", r, err)
		}
	}
	return out
}

func TestARepellingBlastIsAHitRider(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b := standard("class:warlock", 5)
	b.Cantrips = []string{"spell:eldritch-blast"}
	b.FeatureChoices = []string{"feature:eldritch-invocation-repelling-blast"}
	got := ridersOf(t, Derive(b, c))
	want := riderSheet{
		Key: "feature:eldritch-invocation-repelling-blast", NamePT: "Invocação Mística: Explosão Repulsiva",
		Line: "spell:eldritch-blast", ForcedMove: "push", ForcedMoveFt: 10, Frequency: "each_hit",
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("hit riders = %+v, want %+v", got, want)
	}
}

func TestATablesHitRidersAreDerivedEachWithItsKey(t *testing.T) {
	t.Parallel()
	o := stateOverlay(effectsFromJSON(t,
		`{"type":"hit_rider","forced_move":"pull","forced_move_ft":15,"save_ability":"str","ability":"str","text_pt":"Puxa."}`,
		`{"type":"hit_rider","forced_move":"push","forced_move_ft":5,"frequency":"each_hit","line":"equipment:dagger"}`,
	))
	c := withOverlay(t, o)
	d := Derive(stateBuild(5), c)
	got := ridersOf(t, d)
	i := slices.IndexFunc(d.Abilities, func(a AbilityScore) bool { return a.Ability == STR })
	want := []riderSheet{
		{
			Key: stateFeature, NamePT: "Postura Firme", Table: true, ForcedMove: "pull", ForcedMoveFt: 15, Frequency: "once_per_turn",
			SaveAbility: "str", SaveDC: 8 + d.ProficiencyBonus + d.Abilities[i].Modifier, TextPT: "Puxa.",
		},
		{Key: stateFeature + "#2", NamePT: "Postura Firme", Table: true, Line: "equipment:dagger", ForcedMove: "push", ForcedMoveFt: 5, Frequency: "each_hit"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("hit riders = %+v, want %+v", got, want)
	}
}

func TestAHitRiderHoldsOnlyWhileItsState(t *testing.T) {
	t.Parallel()
	effects := append(stanceEffects(), effectsFromJSON(t, `{"type":"hit_rider","forced_move":"push","forced_move_ft":10,"while":"postura"}`)...)
	c := withOverlay(t, stateOverlay(effects))
	if got := ridersOf(t, Derive(stateBuild(5), c)); len(got) != 0 {
		t.Errorf("state off: hit riders = %+v, want none", got)
	}
	if got := ridersOf(t, Derive(stateBuild(5, stateKeyOfTest()), c)); len(got) != 1 {
		t.Errorf("state on: hit riders = %+v, want one", got)
	}
}

func TestAHitRiderRefusalNamesItsField(t *testing.T) {
	t.Parallel()
	const move = `"type":"hit_rider","forced_move":"push","forced_move_ft":10`
	cases := []struct{ name, effect, field, reason string }{
		{"no direction", `{"type":"hit_rider","forced_move_ft":10}`, ".forced_move", ReasonValue},
		{"an unknown direction", `{"type":"hit_rider","forced_move":"up","forced_move_ft":10}`, ".forced_move", ReasonValue},
		{"no distance", `{"type":"hit_rider","forced_move":"push"}`, ".forced_move_ft", ReasonValue},
		{"no step of 5", `{"type":"hit_rider","forced_move":"push","forced_move_ft":12}`, ".forced_move_ft", ReasonValue},
		{"past 60", `{"type":"hit_rider","forced_move":"push","forced_move_ft":65}`, ".forced_move_ft", ReasonValue},
		{"negative", `{"type":"hit_rider","forced_move":"push","forced_move_ft":-5}`, ".forced_move_ft", ReasonValue},
		{"an unknown frequency", `{` + move + `,"frequency":"twice"}`, ".frequency", ReasonValue},
		{"a save with no ability for the DC", `{` + move + `,"save_ability":"str"}`, ".ability", ReasonValue},
		{"an ability for the DC with no save", `{` + move + `,"ability":"str"}`, ".ability", ReasonValue},
		{"an unknown save", `{` + move + `,"save_ability":"luck","ability":"str"}`, ".save_ability", ReasonValue},
		{"an unknown ability", `{` + move + `,"save_ability":"str","ability":"luck"}`, ".ability", ReasonValue},
		{"a spell with a save", `{` + move + `,"line":"spell:fireball"}`, ".line", ReasonValue},
		{"a melee spell attack with a save", `{` + move + `,"line":"spell:contagion"}`, ".line", ReasonValue},
		{"another melee spell attack with a save", `{` + move + `,"line":"spell:plane-shift"}`, ".line", ReasonValue},
		{"a ranged spell attack with a save", `{` + move + `,"line":"spell:ray-of-enfeeblement"}`, ".line", ReasonValue},
		{"a spell with neither", `{` + move + `,"line":"spell:magic-missile"}`, ".line", ReasonValue},
		{"a line that names nothing", `{` + move + `,"line":"Sem Linha"}`, ".line", ReasonReference},
		{"a spell that does not exist", `{` + move + `,"line":"spell:nenhuma"}`, ".line", ReasonReference},
		{"a field of another type", `{` + move + `,"value":"1"}`, ".value", ReasonValue},
		{"a push on a note", `{"type":"note","text_pt":"x","forced_move":"push"}`, ".forced_move", ReasonValue},
		{"a distance on a note", `{"type":"note","text_pt":"x","forced_move_ft":5}`, ".forced_move_ft", ReasonValue},
		{"a save on a note", `{"type":"note","text_pt":"x","save_ability":"str"}`, ".save_ability", ReasonValue},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := stateOverlay(effectsFromJSON(t, tc.effect))
			o.Strict = []string{stateSubclass}
			_, err := loadForTest(t).With(o)
			var oe *OverlayError
			if !errors.As(err, &oe) {
				t.Fatalf("error = %v, want a refusal", err)
			}
			want := "subclasses[0].levels[0].features[0].effects[0]" + tc.field
			if oe.Field != want || oe.Reason != tc.reason {
				t.Errorf("error = %v (field %s, %s), want %s %s", err, oe.Field, oe.Reason, want, tc.reason)
			}
		})
	}
}

func TestAHitRiderIsOnTheMenuWithItsFields(t *testing.T) {
	t.Parallel()
	menu := loadForTest(t).EffectMenu()
	i := slices.IndexFunc(menu.Types, func(ty MenuType) bool { return ty.Type == "hit_rider" })
	if i < 0 {
		t.Fatal("no hit_rider on the menu")
	}
	var names []string
	for _, f := range menu.Types[i].Fields {
		names = append(names, f.Name)
	}
	hint := menu.Types[i].HintPT
	if !strings.Contains(hint, "1,5 a 18 m") || strings.Contains(hint, " ft") || strings.Contains(hint, "chave") {
		t.Errorf("hint = %q, want the distance in meters and no instruction for a field the page does not have", hint)
	}
	want := []string{"forced_move", "forced_move_ft", "hit_effect", "lasts", "duration_rounds", "frequency", "save_ability", "ability", "line", "when", "while", "text_pt"}
	if !slices.Equal(names, want) {
		t.Errorf("fields = %v, want %v", names, want)
	}
}
