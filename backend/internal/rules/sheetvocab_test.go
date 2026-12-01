package rules

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The vocabulary of the sheet scenarios: a key an expect names must be a key of the content, or a read that
// names a key nobody has would pass with "" for an empty value. The content knows a key by its name, so a key
// it has no name for is not one of its keys.
//
// A flag must be one of effectFlags, and a resource of a count_total must be named "resource:<key>" in the content,
// the SRD resources' names that the engine's resourceDefined reads (a resource that only an effect defines is not
// accepted here). The rules package keeps no list of issue codes (only separate Issue*
// constants) or hint targets, so those reads are not checked here.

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
	case "count_total":
		if strings.HasPrefix(e.Count, "resource:") {
			keys[e.Count] = "resource"
		}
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

// shKeyPrefix is the prefix every key of a kind has in the content.
var shKeyPrefix = map[string]string{
	"spell": "spell:", "language": "language:", "skill": "skill:", "class": "class:", "damage type": "damage-type:",
	"resource": "resource:",
}

// shVocabulary lists, sorted, the keys of the expects that the content has no name for, that are of another kind,
// or (for a flag) that are on no menu.
func shVocabulary(c *Content, list []scenariotest.Expect) []string {
	var problems []string
	for _, e := range list {
		if e.Read == "flag" && e.Key != "" && !slices.Contains(effectFlags, e.Key) {
			problems = append(problems, fmt.Sprintf("expect flag: %q is no flag of the rules", e.Key))
		}
		for key, what := range shContentKeys(e) {
			prefix := shKeyPrefix[what]
			if c.NamePT(key) == "" || !strings.HasPrefix(key, prefix) {
				problems = append(problems, fmt.Sprintf("expect %s: %s %q is no key of the content", e.Read, what, key))
			}
		}
	}
	slices.Sort(problems)
	return problems
}
