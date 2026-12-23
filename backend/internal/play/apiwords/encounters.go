package apiwords

import (
	"fmt"
	"math"
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/names"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/encounter"
)

const (
	// MaxEncounterEntries is how many kinds of creature an encounter lists.
	MaxEncounterEntries = 20
	// MaxEntryCount is the most monsters of one creature in an entry: a combat holds 40.
	MaxEntryCount = 40
)

// Party is who an encounter is measured against: the members and their levels, how many combatants they bring and how
// many a combat holds.
type Party struct {
	Members                 []*playv1.EncounterPartyMember
	Levels                  []int
	Fighters, MaxCombatants int
}

func n32(n int) int32 { return within(n, 0, math.MaxInt32) }

// CreatureSummary is a creature as a list row shows it (the bestiary's CreatureSummary).
func CreatureSummary(e rules.CreatureEntry) *rulesv1.CreatureSummary {
	return &rulesv1.CreatureSummary{
		Key: e.Key, Name: e.Name, NamePt: e.NamePT, Size: e.Size, SizePt: e.SizeNamePT,
		Type: e.Type, TypePt: e.TypeNamePT, Subtype: e.Subtype, ChallengeRating: e.ChallengeRating, Xp: n32(e.XP),
		CanFly: e.CanFly, CanSwim: e.CanSwim, ArmorClass: n32(e.ArmorClass), HitPoints: n32(e.HitPoints),
	}
}

var bandOf = map[encounter.Band]playv1.EncounterBand{
	encounter.BandLow:      playv1.EncounterBand_ENCOUNTER_BAND_LOW,
	encounter.BandModerate: playv1.EncounterBand_ENCOUNTER_BAND_MODERATE,
	encounter.BandHigh:     playv1.EncounterBand_ENCOUNTER_BAND_HIGH,
	encounter.BandAbove:    playv1.EncounterBand_ENCOUNTER_BAND_ABOVE_HIGH,
}

// Evaluation measures the entries against the party and writes the answer. base are the base names saved with the
// entries, or nil.
func Evaluation(c *rules.Content, p Party, entries []encounter.Entry, base []string) (*playv1.EncounterEvaluation, error) {
	ev, err := c.EvaluateEncounter(p.Levels, entries)
	if err != nil {
		return nil, fmt.Errorf("measure an encounter: %w", err)
	}
	out := &playv1.EncounterEvaluation{
		Party: p.Members, Budget: &playv1.XpBudget{Low: n32(ev.Budget.Low), Moderate: n32(ev.Budget.Moderate), High: n32(ev.Budget.High)},
		TotalXp: n32(ev.TotalXP), CreatureCount: n32(ev.Creatures), Band: bandOf[ev.Band], OverXp: n32(ev.OverXP),
		MaxCr: ev.MaxCR, LowestLevel: n32(ev.LowestLevel),
	}
	aboveCap := false
	for i, l := range ev.Lines {
		line := &playv1.EncounterLine{Creature: CreatureSummary(l.Creature), Count: n32(l.Count), SubtotalXp: n32(l.Subtotal), AboveCap: l.AboveCap}
		if i < len(base) {
			line.Name = base[i]
		}
		out.Lines = append(out.Lines, line)
		aboveCap = aboveCap || l.AboveCap
	}
	if ev.Band == encounter.BandAbove && len(p.Levels) > 0 {
		out.Warnings = append(out.Warnings, playv1.EncounterWarning_ENCOUNTER_WARNING_ABOVE_HIGH)
	}
	if aboveCap {
		out.Warnings = append(out.Warnings, playv1.EncounterWarning_ENCOUNTER_WARNING_ABOVE_CR_CAP)
	}
	if len(p.Levels) == 0 {
		out.Warnings = append(out.Warnings, playv1.EncounterWarning_ENCOUNTER_WARNING_NO_PARTY)
	}
	if ev.Creatures+p.Fighters > p.MaxCombatants {
		out.Warnings = append(out.Warnings, playv1.EncounterWarning_ENCOUNTER_WARNING_TOO_MANY)
	}
	return out, nil
}

// UnknownCreature is the error of a creature key the content does not have; it holds the key.
type UnknownCreature string

func (u UnknownCreature) Error() string { return fmt.Sprintf("%q is not an SRD creature", string(u)) }

// EncounterEntries reads and checks the creatures of a request: each an SRD creature, a count
// of 1 to 40 (unset: 1), a creature once, at most 20 kinds, and a base name of 1 to 30
// characters when there is one. The names, in the order of the entries, come back too. A
// creature the content does not have is an UnknownCreature error.
func EncounterEntries(c *rules.Content, in []*playv1.MonsterGroup, maxName int) (entries []encounter.Entry, base []string, err error) {
	if len(in) > MaxEncounterEntries {
		return nil, nil, fmt.Errorf("an encounter has at most %d kinds of creature", MaxEncounterEntries)
	}
	for i, g := range in {
		count := int(g.GetCount())
		if count == 0 {
			count = 1
		}
		switch {
		case !c.HasCreature(g.GetCreatureKey()):
			return nil, nil, UnknownCreature(g.GetCreatureKey())
		case count < 1 || count > MaxEntryCount:
			return nil, nil, fmt.Errorf("entries[%d].count must be 1 to %d", i, MaxEntryCount)
		case slices.ContainsFunc(entries, func(e encounter.Entry) bool { return e.Key == g.GetCreatureKey() }):
			return nil, nil, fmt.Errorf("entries[%d] repeats a creature", i)
		}
		name := ""
		if strings.TrimSpace(g.GetName()) != "" {
			if name, err = names.Clean(g.GetName(), maxName); err != nil {
				return nil, nil, fmt.Errorf("entries[%d].name %w", i, err)
			}
		}
		entries = append(entries, encounter.Entry{Key: g.GetCreatureKey(), Count: count})
		base = append(base, name)
	}
	return entries, base, nil
}
