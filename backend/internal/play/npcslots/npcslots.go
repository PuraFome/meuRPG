// Package npcslots reads an NPC's spell slots in a combat: what its sheet or stat block gives, less what the fight
// spent of them, counted on the combatant. A cast spends from this reading and the master's card shows it (SRD 5.1,
// Monsters, "Spellcasting").
package npcslots

import (
	"encoding/json"
	"strconv"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// PactKey is the key of the pact slots in the count of a fight; a slot level counts under its number.
const PactKey = "pact"

// Used reads what an NPC's fight spent, by key, from the combatant's stored count.
func Used(stored []byte) map[string]int {
	out := map[string]int{}
	if len(stored) > 0 {
		_ = json.Unmarshal(stored, &out) // a value play wrote
	}
	return out
}

// Free is how many slots are free: the pact slots, or those of a level (1 to 9).
func Free(st link.ReactionStats, used map[string]int, level int32, pact bool) int {
	if pact {
		return max(st.PactSlots-used[PactKey], 0)
	}
	l := int(max(min(level, 9), 1))
	return max(st.SlotsTotal[l-1]-used[strconv.Itoa(l)], 0)
}

// Table is a row for each slot level the NPC has, then its pact slots; a row with none free is listed.
func Table(st link.ReactionStats, used map[string]int) []*rulesv1.SlotChoice {
	var out []*rulesv1.SlotChoice
	row := func(level, total int, pact bool) {
		if total > 0 {
			l := int32(level)                                                                                                       //nolint:gosec // 1 to 9, a slot level
			out = append(out, &rulesv1.SlotChoice{Level: l, Pact: pact, Free: int32(Free(st, used, l, pact)), Total: int32(total)}) //nolint:gosec // a count of slots
		}
	}
	for i, total := range st.SlotsTotal {
		row(i+1, total, false)
	}
	row(st.PactLevel, st.PactSlots, true)
	return out
}

// Fill puts the NPC's slot table and spell attack bonus on the answer; nothing for a combatant with no reading.
func Fill(res *playv1.GetTurnOptionsResponse, st link.ReactionStats, used map[string]int) {
	res.NpcSpellSlots, res.NpcSpellAttackBonus = Table(st, used), st.SpellAttackBonus
}
