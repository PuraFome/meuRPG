// Package summon holds what a summoning spell records of the creatures it brings, over plain values: their names, where
// they came from and the casting the roster keeps. Package play asks the roster and writes the combat.
package summon

import (
	"errors"
	"fmt"

	"github.com/PuraFome/meuRPG/backend/internal/platform/names"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Names reads the names a casting gives its creatures: none, or one for
// each, each 1 to 40 characters on one line (a blank one takes the creature's
// name).
func Names(raw []string, n int) ([]string, error) {
	if len(raw) == 0 {
		return make([]string, n), nil
	}
	if len(raw) != n {
		return nil, errors.New("summon.names must be empty or have one name for each creature")
	}
	out := make([]string, n)
	for i, r := range raw {
		if r == "" {
			continue
		}
		name, err := names.Clean(r, 40)
		if err != nil {
			return nil, fmt.Errorf("summon.names[%d] %w", i, err)
		}
		out[i] = name
	}
	return out, nil
}

// SourceTable is the source of the creatures of a table spell's summon.
const SourceTable = "table"

// SourceSteed is the source of the steed of Find Steed.
const SourceSteed = "find_steed"

// SourceOf is where a creature of the spell came from, as the table says: a table spell's summon (chk.Table)
// or one of the SRD's spells.
func SourceOf(spellKey string, chk link.SummonSpell) string {
	if chk.Table {
		return SourceTable
	}
	switch spellKey {
	case "spell:find-familiar":
		return "familiar"
	case "spell:animate-dead":
		return "animate_dead"
	case "spell:conjure-animals":
		return "conjure_animals"
	case "spell:find-steed":
		return SourceSteed
	}
	return ""
}

// Casting is the casting to record in the roster: the creatures of the check, from the slot of the circle
// (0 for a ritual), with the source and, for a table spell, its key and rule.
func Casting(campaignID, characterID, spellKey, groupID string, slot int, chk link.SummonSpell, specs []link.CreatureSpec) link.Summon {
	sm := link.Summon{
		CampaignID: campaignID, CharacterID: characterID, Source: SourceOf(spellKey, chk), GroupID: groupID, Slot: slot,
		Concentration: chk.Concentration, Creatures: specs,
	}
	if chk.Table {
		sm.SummonKey, sm.OwnInitiative, sm.MaxLive, sm.ReplacesSame = spellKey, chk.TurnMode == rules.SummonTurnOwnInitiative, chk.MaxLive, chk.ReplacesSame
	}
	return sm
}

// Specs are the creatures of a choice, with their names.
func Specs(made []link.SummonedForm, given []string) []link.CreatureSpec {
	out := make([]link.CreatureSpec, len(made))
	for i, m := range made {
		out[i] = link.CreatureSpec{MonsterKey: m.MonsterKey, Name: given[i], Attack: m.Attack, CreatureType: m.CreatureType, Mount: m.Mount, MinInt: m.MinInt}
	}
	return out
}
