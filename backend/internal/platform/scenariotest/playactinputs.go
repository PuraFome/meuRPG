package scenariotest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// playActInputs lists the inputs each act takes in any mode. The parse refuses an input an act does not take.
// `cast` and `add_effect` take other inputs in a combat and outside one: playModeInputs narrows them once the setup is known.
var playActInputs = map[string][]string{
	"attack":              {"who", "target", "weapon", "as_reaction", "answers_offer", "extras", "roll_mode", "reason"},
	"cast":                {"who", "spell", "slot", "targets", "origin", "as_ritual", "label"},
	"move":                {"who", "to", "jump", "height_dft"},
	"place":               {"who", "to"},
	"stand_up":            {"who"},
	"action":              {"who", "key"},
	"hide":                {"who", "key"},
	"help":                {"who", "kind", "ally", "task", "target"},
	"ready":               {"who", "trigger", "kind", "action", "target", "spell", "slot"},
	"fire_readied":        {"who"},
	"cancel_readied":      {"who"},
	"end_turn":            {"who"},
	"death_save":          {"who"},
	"adjust_hit_points":   {"who", "damage", "heal", "set", "temp"},
	"adjust_vitals":       {"who", "hp", "temp_hp", "spent"},
	"apply_damage":        {"target", "amount"},
	"discard_damage":      {"target"},
	"set_conditions":      {"who", "conditions"},
	"set_exhaustion":      {"who", "level"},
	"add_effect":          {"targets", "key", "caster", "duration"},
	"end_effect":          {"key", "targets"},
	"set_door":            {"at", "state"},
	"set_hidden":          {"who", "hidden"},
	"set_cover":           {"who", "degree"},
	"offer_opportunity":   {"mover", "reactor"},
	"decline_opportunity": {"mover", "reactor"},
	"skip_opportunity":    {"mover", "reactor"},
	"reveal_hider":        {"who"},
	"confirm_death":       {"who"},
	"set_side":            {"who", "side"},
	"undo":                {},
	"confirm_cast":        {"cast"},
	"rest":                {"kind", "hit_dice", "without_food", "restore_dawn"},
	"spend_hit_die":       {"who", "sides"},
	"arcane_recovery":     {"who", "slots"},
	"natural_recovery":    {"who", "slots"},
	"dawn":                {},
	"spend_charges":       {"who", "item", "amount"},
	"roll_last_charge":    {"who", "item"},
	"use_consumable":      {"who", "item", "target"},
	"inspire":             {"who", "target"},
	"advance_time":        {"seconds"},
	"attune":              {"who", "item", "attuned"},
}

// playActRequired lists the inputs an act cannot go without; the parse refuses an act that leaves one out.
// An input that is optional, or that only some uses of the act need (a cantrip's slot, a high jump's square), is not here.
var playActRequired = map[string][]string{
	"attack": {"who", "target", "weapon"}, "cast": {"who", "spell"}, "move": {"who"}, "place": {"who", "to"},
	"stand_up": {"who"}, "action": {"who", "key"}, "hide": {"who"}, "help": {"who", "kind"},
	"ready": {"who", "trigger", "kind"}, "fire_readied": {"who"}, "cancel_readied": {"who"}, "end_turn": {"who"},
	"death_save": {"who"}, "adjust_hit_points": {"who"}, "adjust_vitals": {"who"}, "apply_damage": {"target"},
	"discard_damage": {"target"}, "set_conditions": {"who", "conditions"}, "set_exhaustion": {"who", "level"},
	"add_effect": {"targets", "key"}, "end_effect": {"key", "targets"}, "set_door": {"at", "state"},
	"set_hidden": {"who", "hidden"}, "set_cover": {"who", "degree"}, "offer_opportunity": {"mover", "reactor"},
	"decline_opportunity": {"mover", "reactor"}, "skip_opportunity": {"mover", "reactor"}, "reveal_hider": {"who"},
	"confirm_death": {"who"}, "set_side": {"who", "side"}, "confirm_cast": {"cast"}, "rest": {"kind"},
	"spend_hit_die": {"who", "sides"}, "arcane_recovery": {"who", "slots"}, "natural_recovery": {"who", "slots"},
	"spend_charges": {"who", "item", "amount"}, "roll_last_charge": {"who", "item"}, "use_consumable": {"who", "item"},
	"inspire": {"who", "target"}, "advance_time": {"seconds"}, "attune": {"who", "item", "attuned"},
}

// playModeInputs lists the inputs of the acts whose table differs in a combat (true) and outside one (false).
var playModeInputs = map[string]map[bool][]string{
	"cast": {
		true:  {"who", "spell", "slot", "targets", "origin"},
		false: {"who", "spell", "slot", "targets", "as_ritual", "label"},
	},
	"add_effect": {
		true:  {"targets", "key", "caster", "duration"},
		false: {"targets", "key", "duration"},
	},
}

// checkActInputs fails when the raw inputs of an act name one the act does not take or leave out one it requires.
// It returns the inputs the act names.
func checkActInputs(act string, raw json.RawMessage) ([]string, error) {
	m := map[string]json.RawMessage{}
	if !isNull(raw) {
		var err error
		if m, err = rawObject(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", act, err)
		}
	}
	given := sortedKeys(m)
	for _, k := range given {
		if !slices.Contains(playActInputs[act], k) {
			return nil, fmt.Errorf("%s does not take %q (it takes %s)", act, k, takes(playActInputs[act]))
		}
	}
	for _, k := range playActRequired[act] {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("%s needs %q", act, k)
		}
	}
	return given, nil
}

// checkActMode fails when an act names an input its table does not have in a combat (or outside one).
func checkActMode(a Act, combat bool) error {
	where := map[bool]string{true: "in a combat", false: "outside a combat"}[combat]
	if allowed, ok := playModeInputs[a.Name]; ok {
		for _, k := range a.Given {
			if !slices.Contains(allowed[combat], k) {
				return fmt.Errorf("%s does not take %q %s (it takes %s)", a.Name, k, where, takes(allowed[combat]))
			}
		}
	}
	d := a.Args.Duration
	switch {
	case d == nil:
	case combat && d.Seconds != 0:
		return fmt.Errorf("%s: a duration counts rounds in a combat, not seconds", a.Name)
	case !combat && (d.Rounds != 0 || d.Anchor != ""):
		return fmt.Errorf("%s: a duration counts seconds outside a combat, with no rounds and no anchor", a.Name)
	}
	return nil
}

// checkActModes checks each act against the table of the setup's combat flag.
func checkActModes(acts []Act, combat bool) error {
	for _, a := range acts {
		if err := checkActMode(a, combat); err != nil {
			return err
		}
	}
	return nil
}

func takes(inputs []string) string {
	if len(inputs) == 0 {
		return "no input"
	}
	return strings.Join(inputs, ", ")
}
