package rules

import (
	"encoding/json"
	"fmt"

	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The vocabulary of the sheet scenarios: a key an expect names must be a key of the content, or a read that
// names a key nobody has would pass with "" for an empty value. The content knows a key by its Portuguese
// name, so a key it has no name for is not one of its keys.
//
// The rules package keeps no list of flags, resource keys, issue codes (only one constant for each) or hint
// targets, so those reads are not checked here.

// shContentKeys are the keys an expect names that the content must have, with what each one is.
func shContentKeys(e scenariotest.Expect) map[string]string {
	keys := map[string]string{}
	switch e.Read {
	case "spell", "language":
		keys[e.Key] = e.Read
	case "granted_spell":
		keys[e.Key] = "spell"
		keys[e.Source] = "source"
	case "skill":
		if e.Key != "all" {
			keys[e.Key] = "skill"
		}
	case "sense":
		keys["sense:"+e.Key] = "sense"
	case "resistance", "condition_immunity", "damage_reduction", "hint", "choice_offered":
		keys[e.Source] = "source"
	case "spellcasting":
		keys[e.Class] = "class"
	case "weapon":
		keys[shWantedDamageType(e)] = "damage type"
	}
	delete(keys, "")
	return keys
}

// shWantedDamageType is the damage type a weapon expect wants as its value, or "".
func shWantedDamageType(e scenariotest.Expect) string {
	var v string
	if e.Which != "damage_type" || json.Unmarshal(e.Value, &v) != nil {
		return ""
	}
	return v
}

// shVocabulary lists the keys of the expects that the content has no name for.
func shVocabulary(c *Content, list []scenariotest.Expect) []string {
	var problems []string
	for _, e := range list {
		for key, what := range shContentKeys(e) {
			if c.NamePT(key) == "" {
				problems = append(problems, fmt.Sprintf("expect %s: %s %q is no key of the content", e.Read, what, key))
			}
		}
	}
	return problems
}
