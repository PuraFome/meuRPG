// Package encounterview writes the answer of the encounter builder (MR-043): the creatures measured against the party.
package encounterview

import (
	"fmt"
	"math"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/encounter"
)

// Party is who an encounter is measured against, and the most combatants a combat holds.
type Party struct {
	Members                 []*playv1.EncounterPartyMember
	Levels                  []int
	Fighters, MaxCombatants int
}

// count is a count or an XP as an int32: every number the builder sends is small.
func count(n int) int32 { return int32(min(max(n, 0), math.MaxInt32)) } //nolint:gosec // clamped

// Summary is a creature as a list row shows it (the bestiary's CreatureSummary).
func Summary(e rules.CreatureEntry) *rulesv1.CreatureSummary {
	return &rulesv1.CreatureSummary{
		Key: e.Key, Name: e.Name, NamePt: e.NamePT, Size: e.Size, SizePt: e.SizeNamePT,
		Type: e.Type, TypePt: e.TypeNamePT, Subtype: e.Subtype, ChallengeRating: e.ChallengeRating, Xp: count(e.XP),
		CanFly: e.CanFly, CanSwim: e.CanSwim, ArmorClass: count(e.ArmorClass), HitPoints: count(e.HitPoints),
	}
}

var bandOf = map[encounter.Band]playv1.EncounterBand{
	encounter.BandLow:      playv1.EncounterBand_ENCOUNTER_BAND_LOW,
	encounter.BandModerate: playv1.EncounterBand_ENCOUNTER_BAND_MODERATE,
	encounter.BandHigh:     playv1.EncounterBand_ENCOUNTER_BAND_HIGH,
	encounter.BandAbove:    playv1.EncounterBand_ENCOUNTER_BAND_ABOVE_HIGH,
}

// Evaluation measures the entries against the party and writes the answer. base are the
// base names saved with the entries, or nil.
func Evaluation(c *rules.Content, p Party, entries []encounter.Entry, base []string) (*playv1.EncounterEvaluation, error) {
	ev, err := c.EvaluateEncounter(p.Levels, entries)
	if err != nil {
		return nil, fmt.Errorf("measure an encounter: %w", err)
	}
	out := &playv1.EncounterEvaluation{
		Party: p.Members, Budget: &playv1.XpBudget{Low: count(ev.Budget.Low), Moderate: count(ev.Budget.Moderate), High: count(ev.Budget.High)},
		TotalXp: count(ev.TotalXP), CreatureCount: count(ev.Creatures), Band: bandOf[ev.Band], OverXp: count(ev.OverXP),
		MaxCr: ev.MaxCR, LowestLevel: count(ev.LowestLevel),
	}
	aboveCap := false
	for i, l := range ev.Lines {
		line := &playv1.EncounterLine{Creature: Summary(l.Creature), Count: count(l.Count), SubtotalXp: count(l.Subtotal), AboveCap: l.AboveCap}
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
