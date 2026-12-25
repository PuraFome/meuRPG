package rules

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// The push or the pull a table creature's own attack offers on a hit (#874). The names are invented.

// pushingCreature is a wolf-based table creature with two own attacks, the first with the rider of effect.
func pushingCreature(effect *Effect) TableCreature {
	shot := TableCreatureAttack{
		NamePT: "Disparo", RangeFt: 120, DiceCount: 1, DiceSides: 10, DamageType: "damage-type:force", HitRider: effect,
	}
	blow := TableCreatureAttack{NamePT: "Coice", Melee: true, DiceCount: 1, DiceSides: 4, DamageType: "damage-type:bludgeoning"}
	return TableCreature{
		TableEntry: TableEntry{Key: swarmLord, NamePT: spiderName}, BaseKey: spiderKey,
		AbilityScores: map[Ability]int{STR: 18, DEX: 10, CON: 10, INT: 10, WIS: 10, CHA: 10},
		Attacks:       []TableCreatureAttack{shot, blow},
	}
}

func pushEffect(ft int) *Effect {
	return &Effect{Type: "hit_rider", ForcedMove: ForcedMovePush, ForcedMoveFt: ft}
}

// creatureRiders are the riders the sheet of the creature lists, as its stored or its resolved numbers give it.
func creatureRiders(t *testing.T, cr TableCreature, resolved bool) ([]riderSheet, Derived) {
	t.Helper()
	c := withOverlay(t, creatureOverlay(cr))
	var d Derived
	var ok bool
	if resolved {
		snap, found := c.ResolveCreature(swarmLord, owner(5, 3, nil, nil), 0)
		if !found {
			t.Fatal("not resolved")
		}
		d, _, ok = c.ResolvedDerived(snap)
	} else {
		d, ok = c.MonsterDerived(swarmLord)
	}
	if !ok {
		t.Fatal("no sheet")
	}
	return ridersOf(t, d), d
}

func TestACreaturesAttackOffersItsPushWithItsOwnNumbers(t *testing.T) {
	t.Parallel()
	push := pushEffect(10)
	push.SaveAbility, push.Ability, push.TextPT = "str", "str", "O tiro empurra."
	for name, resolved := range map[string]bool{"the content's stat block": false, "a creature with a snapshot": true} {
		got, d := creatureRiders(t, pushingCreature(push), resolved)
		key := swarmLord + "#disparo"
		want := []riderSheet{{
			Key: key, Line: key, NamePT: "Empurrão", Table: true, ForcedMove: "push", ForcedMoveFt: 10, Frequency: ExtraDamageOncePerTurn,
			SaveAbility: "str", SaveDC: 8 + d.ProficiencyBonus + 4, TextPT: "O tiro empurra.",
		}}
		if !slices.Equal(got, want) {
			t.Errorf("%s: hit riders = %+v, want %+v", name, got, want)
		}
		if !slices.ContainsFunc(d.Attacks, func(a Attack) bool { return a.Key == key }) {
			t.Errorf("%s: no attack %s in the sheet", name, key)
		}
	}
}

func TestACreaturesPullHasItsNameAndItsFrequency(t *testing.T) {
	t.Parallel()
	pull := &Effect{Type: "hit_rider", ForcedMove: ForcedMovePull, ForcedMoveFt: 5, Frequency: ExtraDamageEachHit}
	got, _ := creatureRiders(t, pushingCreature(pull), false)
	if len(got) != 1 || got[0].NamePT != "Puxão" || got[0].Frequency != ExtraDamageEachHit || got[0].SaveDC != 0 || got[0].ForcedMove != "pull" {
		t.Errorf("hit riders = %+v, want a pull of each hit with no save", got)
	}
}

func TestACreatureWithNoRiderOffersNone(t *testing.T) {
	t.Parallel()
	if got, _ := creatureRiders(t, pushingCreature(nil), false); len(got) != 0 {
		t.Errorf("hit riders = %+v, want none", got)
	}
}

func TestACreaturesHitRiderRefusalNamesItsField(t *testing.T) {
	t.Parallel()
	const move = `"type":"hit_rider","forced_move":"push","forced_move_ft":10`
	cases := []struct{ name, effect, field, reason, says string }{
		{"another type", `{"type":"note","text_pt":"x"}`, ".type", ReasonValue, ""},
		{"a lasting effect", `{"type":"hit_rider","hit_effect":{"conditions":["condition:prone"]},"lasts":"end_of_holder_turn"}`, ".hit_effect", ReasonValue, "push or a pull"},
		{"a move and a lasting effect", `{` + move + `,"hit_effect":{"conditions":["condition:prone"]}}`, ".hit_effect", ReasonValue, "push or a pull"},
		{"a line", `{` + move + `,"line":"equipment:dagger"}`, ".line", ReasonValue, ""},
		{"a state", `{` + move + `,"while":"postura"}`, ".while", ReasonValue, ""},
		{"a condition", `{` + move + `,"when":"level() > 1"}`, ".when", ReasonValue, ""},
		{"no direction", `{"type":"hit_rider","forced_move_ft":10}`, ".forced_move", ReasonValue, ""},
		{"no step of 5", `{"type":"hit_rider","forced_move":"push","forced_move_ft":12}`, ".forced_move_ft", ReasonValue, ""},
		{"an unknown frequency", `{` + move + `,"frequency":"twice"}`, ".frequency", ReasonValue, ""},
		{"a save with no ability for the DC", `{` + move + `,"save_ability":"str"}`, ".ability", ReasonValue, ""},
		{"lasts with a move", `{` + move + `,"lasts":"end_of_holder_turn"}`, ".lasts", ReasonValue, ""},
		{"a field of another type", `{` + move + `,"value":"1"}`, ".value", ReasonValue, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := creatureOverlay(pushingCreature(&effectsFromJSON(t, tc.effect)[0]))
			o.Strict = []string{swarmLord}
			_, err := loadForTest(t).With(o)
			var oe *OverlayError
			if !errors.As(err, &oe) {
				t.Fatalf("error = %v, want a refusal", err)
			}
			want := ".attacks[0].hit_rider" + tc.field
			ok := slices.ContainsFunc(oe.Violations(), func(v *OverlayError) bool {
				return strings.HasSuffix(v.Field, want) && v.Reason == tc.reason && strings.Contains(v.Message, tc.says)
			})
			if !ok {
				t.Errorf("refused at %+v, want %s (%s) saying %q", oe.Violations(), want, tc.reason, tc.says)
			}
		})
	}
}

// A creature's hit_rider has the bounds a feature's effect has, whether the entry is being written or only read.
func TestACreaturesHitRiderHasTheBoundsOfAFeaturesEffect(t *testing.T) {
	t.Parallel()
	long := slices.Repeat([]string{"x"}, maxEffectList+1)
	cases := []struct {
		field, reason string
		edit          func(e *Effect)
	}{
		{".text_pt", ReasonText, func(e *Effect) { e.TextPT = strings.Repeat("a", maxTextRunes+1) }},
		{".tags", ReasonLimit, func(e *Effect) { e.Tags = long }},
		{".targets", ReasonLimit, func(e *Effect) { e.Targets = long }},
		{".from", ReasonLimit, func(e *Effect) { e.From = long }},
		{".spells", ReasonLimit, func(e *Effect) { e.Spells = long }},
	}
	for _, tc := range cases {
		for name, strict := range map[string][]string{"written": {swarmLord}, "read": nil} {
			t.Run(tc.field+" "+name, func(t *testing.T) {
				t.Parallel()
				push := pushEffect(10)
				tc.edit(push)
				o := creatureOverlay(pushingCreature(push))
				o.Strict = strict
				_, err := loadForTest(t).With(o)
				var oe *OverlayError
				if !errors.As(err, &oe) {
					t.Fatalf("error = %v, want a refusal", err)
				}
				if want := "creatures[0].attacks[0].hit_rider" + tc.field; oe.Field != want || oe.Reason != tc.reason {
					t.Errorf("error = %v (field %s, %s), want %s %s", err, oe.Field, oe.Reason, want, tc.reason)
				}
			})
		}
	}
}

// The stored snapshot of a creature's numbers does not hold the rider: the entry's own is what it offers.
func TestASnapshotOfACreatureHoldsNoHitRider(t *testing.T) {
	t.Parallel()
	push := pushEffect(10)
	push.TextPT = "O tiro empurra."
	c := withOverlay(t, creatureOverlay(pushingCreature(push)))
	snap, found := c.ResolveCreature(swarmLord, owner(5, 3, nil, nil), 0)
	if !found {
		t.Fatal("not resolved")
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "HitRider") || strings.Contains(string(raw), push.TextPT) {
		t.Errorf("snapshot = %s, want no hit_rider", raw)
	}
	var stored ResolvedCreature
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	d, _, ok := c.ResolvedDerived(stored)
	if !ok {
		t.Fatal("no sheet")
	}
	if got := ridersOf(t, d); len(got) != 1 || got[0].TextPT != push.TextPT || got[0].ForcedMoveFt != 10 {
		t.Errorf("hit riders = %+v, want the entry's push", got)
	}
}
