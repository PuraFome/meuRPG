package contestrule

import (
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/advantage"
	"github.com/PuraFome/meuRPG/backend/internal/play/damagesteps"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The Portuguese sentences of the circumstances behind a roll (names_pt.json has the
// conditions' names).
const (
	NoteHelp         = "help"
	NoteFavor        = "favor"
	NoteFavorLost    = "favor_lost"
	NoteEffectBonus  = "effect_bonus"
	noteUnseen       = "unseen_attacker"
	NotePoisoned     = "poisoned"
	labelUnseen      = "Atacante não visto"
	LabelPoisoned    = "Envenenado"
	LabelFavor       = advantage.LabelFavor
	DefaultHideRefus = "Alguém vê você claramente: não dá para se esconder agora."
)

// labelArmorUntrained names the armor or shield the character is not proficient with, as a source of a roll.
const labelArmorUntrained = advantage.LabelArmorUntrained

// Note is one circumstance behind a roll's mode, as a roll keeps it.
type Note struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Adv   bool   `json:"adv,omitempty"`
	// Value is for an effect_bonus: the flat bonus a lasting effect added (Label is the effect's name).
	Value int `json:"value,omitempty"`
	// Hidden says the roller may not read the source behind the note: the master hides it (RN-10). It is stored with the note,
	// so every read of the roll follows the rule: only the master reads what the source is (proto). The Inspiração's judgement
	// leaves these sources out as well (notesSources).
	Hidden bool `json:"hidden,omitempty"`
	// Shown says the source was judged readable by the roller when the note was stored. A note with neither flag has no
	// judgement stored, and its source reads as hidden unless the note is the roller's own act (hiddenFromOwner).
	Shown bool `json:"shown,omitempty"`
}

// Judged is the note with the hiding rule's answer for its source stored.
func (n Note) Judged(hidden bool) Note {
	n.Hidden, n.Shown = hidden, !hidden
	return n
}

// HiddenFromOwner says the source behind the note is not the roller's to read: the master hid it, or no judgement was stored
// and the source is one the master can hide (a condition, an effect, a creature).
func (n Note) HiddenFromOwner() bool {
	if n.Hidden || n.Shown {
		return n.Hidden
	}
	switch n.Kind {
	case NoteFavor, NoteFavorLost, NoteCutting:
		return false
	}
	return true
}

// GivesMode says the note is a circumstance of the roll's mode: a bonus and the note of an Inspiração that was not spent are not.
func (n Note) GivesMode() bool { return n.Kind != NoteEffectBonus && n.Kind != NoteFavorLost }

// Proto is the note as the reader gets it. A roll is read by the master and by its roller's own player alone, so any
// reader but the master is the owner: the source of a hidden note reads "Outra fonte" to them (a bonus keeps its value, a
// circumstance keeps its advantage or disadvantage), and a player's own effect of the owner's audience keeps its name.
func (n Note) Proto(master bool) *playv1.RollNote {
	kind, label := n.Kind, n.Label
	if n.HiddenFromOwner() && !master {
		kind, label = n.maskedKind(), damagesteps.OtherSource
	}
	if n.Kind == NoteEffectBonus {
		label = fmt.Sprintf("%s %+d", label, n.Value)
	}
	return &playv1.RollNote{Kind: kind, LabelPt: label, Advantage: n.Adv}
}

// maskedKind is the kind a hidden note shows: a bonus keeps its own (it says only that something added to the roll), a
// circumstance says no more than its label does.
func (n Note) maskedKind() string {
	if n.Kind == NoteEffectBonus {
		return n.Kind
	}
	return "other"
}

// NotesProto is the notes of a roll as the reader gets them: a hidden source is masked for any reader but the master.
func NotesProto(notes []Note, master bool) []*playv1.RollNote {
	var out []*playv1.RollNote
	for _, n := range notes {
		out = append(out, n.Proto(master))
	}
	return out
}

// CheckSourceNotes are the notes of the circumstances SaveMode lists for an ability check.
var CheckSourceNotes = map[string]Note{
	combat.SourcePoisonedCheck:   {Kind: NotePoisoned, Label: LabelPoisoned},
	combat.SourceFrightenedCheck: {Kind: "frightened", Label: "Amedrontado"},
	combat.SourceRageStrength:    {Kind: "rage", Label: "Fúria", Adv: true},
	combat.SourceStealthArmor:    {Kind: "armor_stealth", Label: "Armadura que atrapalha a furtividade"},
	combat.SourceArmorUntrained:  {Kind: "armor_untrained", Label: labelArmorUntrained},
	combat.SourceExhaustionCheck: {Kind: "exhaustion", Label: "Exaustão"},
	combat.SourceEffectCheck:     {Kind: "effect", Label: "Efeito ativo", Adv: true},
	// The sun is the master's (RN-20, RN-29): the note a player could read says neither what it is nor that it is the sun.
	combat.SourceSunlightPerception: {Kind: "other", Label: damagesteps.OtherSource},
	combat.SourceSunlightSave:       {Kind: "other", Label: damagesteps.OtherSource},
}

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
func NotesMode(notes []Note) combat.CheckMode {
	sources := make([]combat.CheckSource, 0, len(notes))
	for _, n := range notes {
		if !n.GivesMode() {
			continue // a bonus says nothing of advantage, nor does the note of an Inspiração that was not spent
		}
		sources = append(sources, combat.CheckSource{Kind: n.Kind, Advantage: n.Adv})
	}
	return combat.ResolveCheckMode(sources)
}

// NoteCutting is the kind of the note Cutting Words leaves on a roll, which is never hidden from the roller.
const NoteCutting = "cutting_words"
