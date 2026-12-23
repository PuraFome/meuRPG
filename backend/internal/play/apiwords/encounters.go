package apiwords

import (
	"fmt"
	"math"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/encounter"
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
