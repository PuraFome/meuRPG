package rules

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The lasting effect of a hit_rider. The names are invented. The effects are read through JSON, as the content stores them.

const (
	chill  = `"type":"hit_rider","hit_effect":{"modifiers":[{"kind":"attack_disadvantage","except_source":true}],"PlayerLabelPT":"Frio nos Ossos"}`
	daring = `"type":"hit_rider","hit_effect":{"conditions":["condition:frightened"],"visibility":"public"}`
)

func TestAHitRiderLeavesALastingEffect(t *testing.T) {
	t.Parallel()
	c := withOverlay(t, stateOverlay(effectsFromJSON(t,
		`{"type":"hit_rider","forced_move":"push","forced_move_ft":10}`,
		`{`+chill+`,"lasts":"start_of_holder_turn","save_ability":"con","ability":"str"}`,
		`{`+daring+`,"lasts":"end_of_holder_turn"}`,
		`{`+daring+`,"duration_rounds":"3"}`,
	)))
	got := map[string]string{}
	for _, r := range ridersOf(t, Derive(stateBuild(5), c)) {
		got[r.Key] = r.EffectKey + "/" + r.ForcedMove
	}
	want := map[string]string{
		stateFeature: "/push", stateFeature + "#2": stateFeature + "#2/",
		stateFeature + "#3": stateFeature + "#3/", stateFeature + "#4": stateFeature + "#4/",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("riders = %v, want %v", got, want)
	}
	if _, ok := c.CombatEffect(stateFeature); ok {
		t.Error("the push has an effect")
	}
	for n, dur := range map[string]EffectDuration{
		"#2": {Kind: EffectDurationUntilStartOfTurnOf, Anchor: EffectAnchorCaster},
		"#3": {Kind: EffectDurationUntilEndOfTurnOf, Anchor: EffectAnchorCaster},
		"#4": {Kind: EffectDurationRounds, Rounds: 3, Anchor: EffectAnchorCaster},
	} {
		d, ok := c.CombatEffect(stateFeature + n)
		if !ok || d.Duration == nil {
			t.Fatalf("%s: effect = %+v, %v", n, d, ok)
		}
		if *d.Duration != dur || d.Key != stateFeature+n || d.Kind != "feature" || d.NamePT != "Postura Firme" || d.Applies != "all" || d.Concentration {
			t.Errorf("%s: effect = %+v, duration %+v, want %+v", n, d, *d.Duration, dur)
		}
	}
}

func TestAHitRidersEffectHoldsWhatItsRiderGave(t *testing.T) {
	t.Parallel()
	c := withOverlay(t, stateOverlay(effectsFromJSON(t,
		`{`+chill+`,"lasts":"start_of_holder_turn"}`,
		`{`+daring+`,"lasts":"end_of_holder_turn"}`,
	)))
	first, _ := c.CombatEffect(stateFeature)
	want2 := []EffectModifier{{Kind: ModifierAttackDisadvantage, ExceptSource: true}}
	if !reflect.DeepEqual(first.Modifiers, want2) || first.PlayerLabelPT != "Frio nos Ossos" || first.Visibility != EffectVisibilityOwner {
		t.Errorf("effect = %+v", first)
	}
	second, _ := c.CombatEffect(stateFeature + "#2")
	if !slices.Equal(second.Conditions, []string{"condition:frightened"}) || second.Visibility != EffectVisibilityPublic {
		t.Errorf("effect = %+v", second)
	}
}

// The key of a rider's effect is found when its entry is archived or off: a running effect keeps its name and clock.
func TestAHitRidersEffectOutlivesItsEntry(t *testing.T) {
	t.Parallel()
	effects := effectsFromJSON(t, `{`+daring+`,"lasts":"end_of_holder_turn"}`)
	archived := stateOverlay(effects)
	archived.Subclasses[0].Archived = true
	off := stateOverlay(effects)
	off.Off = []string{stateSubclass}
	for name, o := range map[string]Overlay{"archived": archived, "off": off} {
		if d, ok := withOverlay(t, o).CombatEffect(stateFeature); !ok || d.NamePT != "Postura Firme" {
			t.Errorf("%s: effect = %+v, %v", name, d, ok)
		}
	}
}

// A rider's key is a feature's; the catalogue's effects are never one, and the effect of the feature's own use,
// which is kept under the feature's key, is refused beside the first rider.
func TestAHitRidersEffectKeyCollidesWithNone(t *testing.T) {
	t.Parallel()
	for _, k := range loadForTest(t).CombatEffectKeys() {
		if !strings.HasPrefix(k, "effect:") {
			t.Errorf("catalog effect %q could be a rider's key", k)
		}
	}
	use := Effect{Type: "grant_action", Economy: "action", Use: &FeatureUse{Applies: &FeatureApplies{
		Effect: &TableSpellEffect{Modifiers: []EffectModifier{{Kind: ModifierACBonus, Value: 1}}}, EffectRounds: 1,
	}}}
	rider := effectsFromJSON(t, `{`+daring+`,"lasts":"end_of_holder_turn"}`)[0]
	push := effectsFromJSON(t, `{"type":"hit_rider","forced_move":"push","forced_move_ft":10}`)[0]

	for name, effects := range map[string][]Effect{"use first": {use, rider}, "rider first": {rider, use}} {
		o := stateOverlay(effects)
		o.Strict = []string{stateSubclass}
		_, err := loadForTest(t).With(o)
		var oe *OverlayError
		if !errors.As(err, &oe) || !strings.HasSuffix(oe.Field, ".hit_effect") || oe.Reason != ReasonValue {
			t.Errorf("%s: error = %v, want a refusal at hit_effect", name, err)
		}
	}
	// The second rider has a key of its own.
	c := withOverlay(t, stateOverlay([]Effect{use, push, rider}))
	own, ok := c.CombatSpellEffect(stateFeature)
	hit, hitOK := c.CombatEffect(stateFeature + "#2")
	if !ok || !hitOK || own.Key != stateFeature || hit.Key != stateFeature+"#2" {
		t.Errorf("use effect = %+v, hit effect = %+v", own, hit)
	}
	if _, ok := c.CombatSpellEffect(stateFeature + "#2"); ok {
		t.Error("the hit effect answers as a spell's")
	}
}

func TestAHitEffectRefusalNamesItsField(t *testing.T) {
	t.Parallel()
	const lasts = `,"lasts":"end_of_holder_turn"`
	effect := func(body string) string { return `{"type":"hit_rider","hit_effect":` + body + lasts + `}` }
	cases := []struct{ name, effect, field string }{
		{"a move and an effect", `{` + daring + `,"forced_move":"push","forced_move_ft":10` + lasts + `}`, ".hit_effect"},
		{"neither", `{"type":"hit_rider"}`, ".forced_move"},
		{"a distance with an effect", `{` + daring + `,"forced_move_ft":10` + lasts + `}`, ".forced_move_ft"},
		{"no end", `{` + daring + `}`, ".lasts"},
		{"two ends", `{` + daring + lasts + `,"duration_rounds":"1"}`, ".lasts"},
		{"an unknown end", `{` + daring + `,"lasts":"one_day"}`, ".lasts"},
		{"a formula of rounds", `{` + daring + `,"duration_rounds":"level()"}`, ".duration_rounds"},
		{"no rounds", `{` + daring + `,"duration_rounds":"0"}`, ".duration_rounds"},
		{"over 100 rounds", `{` + daring + `,"duration_rounds":"101"}`, ".duration_rounds"},
		{"rounds with a sign", `{` + daring + `,"duration_rounds":"+2"}`, ".duration_rounds"},
		{"lasts with a move", `{"type":"hit_rider","forced_move":"push","forced_move_ft":10` + lasts + `}`, ".lasts"},
		{"rounds with a move", `{"type":"hit_rider","forced_move":"push","forced_move_ft":10,"duration_rounds":"1"}`, ".duration_rounds"},
		{"lasts on a note", `{"type":"note","text_pt":"x"` + lasts + `}`, ".lasts"},
		{"an effect on a note", `{"type":"note","text_pt":"x","hit_effect":{"conditions":["condition:prone"]}}`, ".hit_effect"},
		{"rounds on a note", `{"type":"note","text_pt":"x","duration_rounds":"1"}`, ".duration_rounds"},
		{"an empty effect", effect(`{}`), ".hit_effect"},
		{"applies", effect(`{"applies":"failed_save","conditions":["condition:prone"]}`), ".hit_effect.applies"},
		{"applies to all", effect(`{"applies":"all","conditions":["condition:prone"]}`), ".hit_effect.applies"},
		{"an aura", effect(`{"aura":{"radius_ft":10,"affects":"allies"},"conditions":["condition:prone"]}`), ".hit_effect.aura"},
		{"an unknown condition", effect(`{"conditions":["condition:bored"]}`), ".hit_effect.conditions[0]"},
		{"next-hit damage", effect(`{"modifiers":[{"kind":"weapon_hit_damage","trigger":"next_hit","die":6,"dice":1}]}`), ".hit_effect.modifiers[0].kind"},
		{"except_source on another kind", effect(`{"modifiers":[{"kind":"ac_bonus","value":1,"except_source":true}]}`), ".hit_effect.modifiers[0].except_source"},
		{"a long label", effect(`{"conditions":["condition:prone"],"PlayerLabelPT":"` + strings.Repeat("a", 31) + `"}`), ".hit_effect.player_label_pt"},
		{"an unknown audience", effect(`{"conditions":["condition:prone"],"visibility":"all"}`), ".hit_effect.visibility"},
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
			if want := "subclasses[0].levels[0].features[0].effects[0]" + tc.field; oe.Field != want {
				t.Errorf("error = %v (field %s), want %s", err, oe.Field, want)
			}
		})
	}
}

func TestExceptSourceIsRefusedOnATableSpell(t *testing.T) {
	t.Parallel()
	_, err := withEffectSpell(t, func(ts *TableSpell) {
		ts.Effect.Modifiers = []EffectModifier{{Kind: ModifierAttackDisadvantage, ExceptSource: true}}
	})
	var oe *OverlayError
	if !errors.As(err, &oe) || !strings.HasSuffix(oe.Field, ".effect.modifiers[0].except_source") {
		t.Errorf("error = %v, want a refusal at except_source", err)
	}
}
