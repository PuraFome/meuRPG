package contestrule

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/rollnote"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// DefaultHideRefus is what an attempt to hide says when the master refuses it with no sentence of their own.
const DefaultHideRefus = "Alguém vê você claramente: não dá para se esconder agora."

// CheckAbilityOf is the ability a skill's check rolls: Strength for Athletics, Wisdom for
// Perception, Dexterity for the rest the contests use.
func CheckAbilityOf(skill string) string {
	switch skill {
	case SkillAthletics:
		return "str"
	case SkillPercept:
		return "wis"
	}
	return "dex"
}

// NotesMode is the mode of a check from the notes that are circumstances of it (a bonus is none).
func NotesMode(notes []rollnote.Note) combat.CheckMode {
	sources := make([]combat.CheckSource, 0, len(notes))
	for _, n := range notes {
		if !n.GivesMode() {
			continue // a bonus says nothing of advantage, nor does the note of an Inspiração that was not spent
		}
		sources = append(sources, combat.CheckSource{Kind: n.Kind, Advantage: n.Adv})
	}
	return combat.ResolveCheckMode(sources)
}
