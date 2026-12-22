// Package vitalsdiff is the payload of the event of a correction of a character's vitals: the numbers before and after.
package vitalsdiff

import (
	"encoding/json"
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Numbers are the numbers a session event keeps about a character's
// vitals: no names, no free text (docs/privacy.md).
type Numbers struct {
	HitPointsCurrent   int32   `json:"hit_points_current"`
	HitPointsTemporary int32   `json:"hit_points_temporary"`
	SpellSlotsUsed     []int32 `json:"spell_slots_used,omitempty"` // index 0 is spell level 1
	PactSlotsUsed      int32   `json:"pact_slots_used,omitempty"`
	HitDiceUsed        int32   `json:"hit_dice_used"`
	// ResourcesUsed are the uses spent of the class and race resources, by
	// resource key.
	ResourcesUsed map[string]int32 `json:"resources_used,omitempty"`
	// The beast of a Wild Shape form and its hit points (MR-037), when there is one.
	WildShapeBeast string `json:"wild_shape_beast,omitempty"`
	WildShapeHP    int32  `json:"wild_shape_hp,omitempty"`
}

func numbersOf(v *playv1.CharacterVitals) Numbers {
	n := Numbers{
		HitPointsCurrent:   v.GetHitPointsCurrent(),
		HitPointsTemporary: v.GetHitPointsTemporary(),
		PactSlotsUsed:      v.GetPactSlots().GetUsed(),
		HitDiceUsed:        v.GetHitDiceUsed(),
		WildShapeBeast:     v.GetWildShape().GetBeastKey(),
		WildShapeHP:        v.GetWildShape().GetHitPointsCurrent(),
	}
	for _, r := range v.GetResources() {
		if r.GetUsed() > 0 {
			if n.ResourcesUsed == nil {
				n.ResourcesUsed = map[string]int32{}
			}
			n.ResourcesUsed[r.GetKey()] = r.GetUsed()
		}
	}
	for _, slot := range v.GetSpellSlots() {
		level := int(slot.GetLevel())
		if level < 1 || level > 9 {
			continue // never: the characters module sends levels 1 to 9
		}
		for len(n.SpellSlotsUsed) < level {
			n.SpellSlotsUsed = append(n.SpellSlotsUsed, 0)
		}
		n.SpellSlotsUsed[level-1] = slot.GetUsed()
	}
	return n
}

// Payload is a character_vitals_adjusted event's payload: the numbers
// before and after, so the history can tell what the master changed and,
// later, undo it.
func Payload(before, after *playv1.CharacterVitals) ([]byte, error) {
	b, err := json.Marshal(struct {
		Before Numbers `json:"before"`
		After  Numbers `json:"after"`
	}{numbersOf(before), numbersOf(after)})
	if err != nil {
		return nil, fmt.Errorf("encode the event payload: %w", err)
	}
	return b, nil
}
