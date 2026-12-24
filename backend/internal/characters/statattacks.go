package characters

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// neverFit are the attacks of a stat block that a basic sheet never held (#1034): the first three that basicAttackOf
// can write are the sheet's, and every other one (a flat damage, no damage, or one after the third) comes from the
// stat block when the combat reads the NPC. One of the three the master took off stays off. This is the rule the
// sheets saved so far were filled with, whatever a new NPC's sheet gets. An action with no damage and no attack roll
// in its text (the octopus's Ink Cloud) is no attack.
func neverFit(content *rules.Content, creature rules.Derived) []rules.Attack {
	const held = 3 // the attacks a basic sheet was filled with
	var out []rules.Attack
	written := 0
	for _, a := range creature.Attacks {
		if _, ok := basicAttackOf(a); ok && written < held {
			written++
			continue
		}
		if plan, ok := content.MonsterActionPlan(a.Key); a.Damage != "" || (ok && plan.Attack != nil) {
			out = append(out, a)
		}
	}
	return out
}

// withNeverFit appends to a basic sheet's attacks those of its creature's stat block that never fit, each keyed by its
// action. One the sheet holds under the same name, typed by the master, wins.
func withNeverFit(content *rules.Content, creature rules.Derived, attacks []rules.Attack) []rules.Attack {
	sheet := attacks
	for _, a := range neverFit(content, creature) {
		if !slices.ContainsFunc(sheet, func(s rules.Attack) bool { return s.Name == cutAttackName(a.NamePT) }) {
			attacks = append(attacks, a)
		}
	}
	return attacks
}

// cutAttackName cuts an attack's name to the length a basic sheet keeps.
func cutAttackName(name string) string {
	if r := []rune(name); len(r) > maxAttackNameLength {
		return string(r[:maxAttackNameLength])
	}
	return name
}
