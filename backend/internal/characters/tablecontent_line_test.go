package characters

import (
	"strings"
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The refusals of TableEffect.line and TableEffect.long_range_ft, at their fields. Every name is invented.

const effectAt = "table_class.levels[0].features[0].effects"

func launcherEffect(name string) *rulesv1.TableEffect {
	return &rulesv1.TableEffect{Type: "pseudo_weapon", AttackName: name, Weapon: "ranged", DamageDice: "1d6", DamageType: "damage-type:force", Ability: "int", RangeFt: 60}
}

// refusedEffects creates a class whose first feature has the effects and returns the violations.
func refusedEffects(t *testing.T, master *user, campaign string, effects ...*rulesv1.TableEffect) []*rulesv1.TableContentViolation {
	t.Helper()
	body := testClass("Outra")
	body.Levels[0].Features[0].Effects = effects
	return master.refused(t, campaign, body)
}

func wantViolation(t *testing.T, name string, vs []*rulesv1.TableContentViolation, field, reason string) {
	t.Helper()
	if len(vs) != 1 || vs[0].GetField() != effectAt+field || vs[0].GetReason() != reason {
		t.Errorf("%s: violations %v, want %s refused (%s)", name, vs, effectAt+field, reason)
	}
}

func TestALineThatNamesNoOneLineIsRefusedAtItsField(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	master := h.newUser("Samuel")
	campaign := h.newCampaign(master, "Mirathel")
	// Another entry of the same table has a line that no other entry may name.
	other := testClass("Primeira")
	other.Levels[0].Features[0].Effects = []*rulesv1.TableEffect{launcherEffect("Lançador de Faíscas")}
	master.addEntry(t, campaign, other)

	rule := func(line string) *rulesv1.TableEffect {
		return &rulesv1.TableEffect{Type: "weapon_rule", Weapon: "any", AttackBonus: 1, Line: line}
	}
	for name, line := range map[string]string{
		"a name nothing has": "Sem Linha", "a line of another entry": "Lançador de Faíscas",
		"a key that is no weapon": "equipment:backpack", "a weapon the content lacks": "equipment:espada-que-nao-existe",
	} {
		wantViolation(t, name, refusedEffects(t, master, campaign, rule(line)), "[0].line", "dangling_reference")
	}
	extra := &rulesv1.TableEffect{Type: "extra_damage", Applies: "any_target", Value: "1", Line: "Sem Linha"}
	wantViolation(t, "an extra damage", refusedEffects(t, master, campaign, extra), "[0].line", "dangling_reference")
	two := refusedEffects(t, master, campaign, launcherEffect("Manoplas do Trovão"), launcherEffect("Manoplas do Trovao"), rule("Manoplas do Trovão"))
	if wantViolation(t, "a name two lines share", two, "[2].line", "bad_value"); len(two) == 1 && !strings.Contains(two[0].GetMessage(), "ambiguous") {
		t.Errorf("message = %q, want it to say ambiguous", two[0].GetMessage())
	}
	note := &rulesv1.TableEffect{Type: "note", TextPt: "x", Line: "equipment:dagger"}
	wantViolation(t, "a line on a note", refusedEffects(t, master, campaign, note), "[0].line", "bad_value")
}

func TestALongRangeThatIsWrongIsRefusedAtItsField(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	master := h.newUser("Samuel")
	campaign := h.newCampaign(master, "Mirathel")
	ranged := func(rng, long int32) *rulesv1.TableEffect {
		e := launcherEffect("Lançador de Faíscas")
		e.RangeFt, e.LongRangeFt = rng, long
		return e
	}
	natural := func(rng, long int32) *rulesv1.TableEffect {
		return &rulesv1.TableEffect{Type: "natural_attack", AttackName: "Manoplas do Trovão", DamageDice: "1d6", DamageType: "damage-type:thunder", Ability: "str", RangeFt: rng, LongRangeFt: long}
	}
	melee := &rulesv1.TableEffect{Type: "pseudo_weapon", AttackName: "Lâmina", Weapon: "melee", DamageDice: "1d6", DamageType: "damage-type:force", Ability: "int", LongRangeFt: 60}
	for _, tc := range []struct {
		name, field string
		e           *rulesv1.TableEffect
	}{
		{"a melee pseudo_weapon", "[0].long_range_ft", melee},
		{"equal to the range", "[0].long_range_ft", ranged(30, 30)},
		{"shorter than the range", "[0].long_range_ft", ranged(30, 20)},
		{"not a multiple of 5", "[0].long_range_ft", ranged(30, 62)},
		{"over 600", "[0].long_range_ft", ranged(30, 605)},
		{"a natural_attack with no range", "[0].long_range_ft", natural(0, 60)},
		{"a natural_attack shorter than its range", "[0].long_range_ft", natural(30, 20)},
		{"a natural range over 300", "[0].range_ft", natural(305, 0)},
		{"a natural range not a multiple of 5", "[0].range_ft", natural(22, 0)},
		{"on a note", "[0].long_range_ft", &rulesv1.TableEffect{Type: "note", TextPt: "x", LongRangeFt: 60}},
	} {
		vs := refusedEffects(t, master, campaign, tc.e)
		if len(vs) != 1 || vs[0].GetField() != effectAt+tc.field {
			t.Errorf("%s: violations %v, want %s refused", tc.name, vs, effectAt+tc.field)
		}
	}
}
