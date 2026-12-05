package scenariotest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// playActInputs lists the inputs each act takes. The parse refuses an input an act does not take.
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

// checkActInputs fails when the raw inputs of an act name one the act does not take.
func checkActInputs(act string, raw json.RawMessage) error {
	if isNull(raw) {
		return nil
	}
	m, err := rawObject(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", act, err)
	}
	for _, k := range sortedKeys(m) {
		if !slices.Contains(playActInputs[act], k) {
			return fmt.Errorf("%s does not take %q (it takes %s)", act, k, takes(playActInputs[act]))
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
