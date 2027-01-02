// Package vitalsdiff is what a change of a character's vitals is, over plain values: the changes a heal and a damage on a
// beast form ask for, the states one ended, and the payload of the event of a correction (the numbers before and after).
package vitalsdiff

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Numbers are the numbers a session event keeps about a character's
// vitals: no names, no free text (docs/privacy.md).
type Numbers struct {
	HitPointsCurrent   int32   `json:"hit_points_current"`
	HitPointsTemporary int32   `json:"hit_points_temporary"`
	HitPointsMax       int32   `json:"-"`                          // to compare, never kept: no correction sets it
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

// NumbersOf are the numbers of a character's vitals.
func NumbersOf(v *playv1.CharacterVitals) Numbers {
	n := Numbers{
		HitPointsCurrent:   v.GetHitPointsCurrent(),
		HitPointsTemporary: v.GetHitPointsTemporary(),
		HitPointsMax:       v.GetHitPointsMax(),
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

// HitPoints are the current, temporary and maximum ones and the beast form's: a correction that moved one of them is said.
func (n Numbers) HitPoints() [4]int32 {
	return [4]int32{n.HitPointsCurrent, n.HitPointsTemporary, n.HitPointsMax, n.WildShapeHP}
}

// Payload is a character_vitals_adjusted event's payload: the numbers
// before and after, so the history can tell what the master changed and,
// later, undo it, and what the change asked of a concentration.
func Payload(before, after *playv1.CharacterVitals, asked Asked) ([]byte, error) {
	b, err := json.Marshal(struct {
		Before Numbers `json:"before"`
		After  Numbers `json:"after"`
		Asked
	}{NumbersOf(before), NumbersOf(after), asked})
	if err != nil {
		return nil, fmt.Errorf("encode the event payload: %w", err)
	}
	return b, nil
}

// HealRequest is the change of a player's character's vitals that a heal of amount makes, and the hit points it regains: up to
// the maximum, and in a beast form the healing is the beast's (MR-037). Both the combat's heal and the heal outside a combat
// write it, so they agree.
func HealRequest(now *playv1.CharacterVitals, amount int32) (*playv1.AdjustCharacterVitalsRequest, int32) {
	if w := now.GetWildShape(); w != nil {
		r := combat.ApplyHeal(int(w.GetHitPointsCurrent()), int(w.GetHitPointsMax()), int(amount))
		return &playv1.AdjustCharacterVitalsRequest{WildShapeHitPointsCurrent: new(clamp(r.HP))}, clamp(r.Healed)
	}
	r := combat.ApplyHeal(int(now.GetHitPointsCurrent()), int(now.GetHitPointsMax()), int(amount))
	return &playv1.AdjustCharacterVitalsRequest{HitPointsCurrent: new(clamp(r.HP))}, clamp(r.Healed)
}

// EndedBetween are the states the vitals had before and no longer have after.
func EndedBetween(before, after *playv1.CharacterVitals) []*playv1.ActiveState {
	var out []*playv1.ActiveState
	for _, st := range before.GetActiveStates() {
		if !slices.ContainsFunc(after.GetActiveStates(), func(a *playv1.ActiveState) bool { return a.GetKey() == st.GetKey() }) {
			out = append(out, st)
		}
	}
	return out
}

// BeastDamageRequest shares a damage on a druid in a beast form (SRD 5.1, "Temporary Hit Points" and Wild Shape): the
// druid's temporary hit points take it first, then the beast's pool, and when the beast falls (left 0) what is left
// (carried) goes to the druid's own hit points. It does not end the form.
func BeastDamageRequest(now *playv1.CharacterVitals, amount int32) (req *playv1.AdjustCharacterVitalsRequest, left, carried int32) {
	dmg := combat.ApplyDamage(int(now.GetWildShape().GetHitPointsCurrent()), int(now.GetHitPointsTemporary()), int(amount))
	left = clamp(dmg.HP)
	req = &playv1.AdjustCharacterVitalsRequest{WildShapeHitPointsCurrent: &left}
	if dmg.Absorbed > 0 {
		req.HitPointsTemporary = new(clamp(dmg.TempHP))
	}
	if carried = clamp(dmg.Excess); carried > 0 { // only a beast at 0 leaves something over
		req.HitPointsCurrent = new(clamp(combat.ApplyDamage(int(now.GetHitPointsCurrent()), 0, dmg.Excess).HP))
	}
	return req, left, carried
}

// DamageTaken is the damage a change of a character's vitals took (SRD 5.1, "Concentration"), the whole blow: the hit
// points lost, the temporary hit points lost and the hit points lost by a beast form, what carried over to the druid once.
// Nothing that went up counts, so a heal, a correction upwards and a larger grant of temporary hit points are 0. It says
// nothing about why a number fell: temporary hit points that ended by themselves are not damage, and no caller asks it of
// such a change.
func DamageTaken(before, after *playv1.CharacterVitals) int32 {
	lost := func(was, is int32) int { return max(int(was)-int(is), 0) }
	taken := lost(before.GetHitPointsCurrent(), after.GetHitPointsCurrent()) + lost(before.GetHitPointsTemporary(), after.GetHitPointsTemporary())
	if w := before.GetWildShape(); w != nil {
		taken += lost(w.GetHitPointsCurrent(), after.GetWildShape().GetHitPointsCurrent()) // a form that ended lost its whole pool
	}
	return clamp(taken)
}

// clamp keeps a number of hit points between 0 and the largest int32.
func clamp(n int) int32 { return conv.Int32(min(max(n, 0), math.MaxInt32)) }

// Pool is the hit points of a combatant that keeps them itself: the current and the temporary ones.
type Pool struct{ HP, Temp int32 }

// HandTaken is the damage the master's hand on a combatant's hit points took (SRD 5.1, Concentration). A damage counts its
// amount, temporary hit points included. A heal counts nothing. An exact number, or a new number of temporary hit points
// alone, counts the hit points and temporary hit points that fell; what went up counts nothing.
func HandTaken(damage, heal bool, amount int32, before, after Pool) int32 {
	switch {
	case damage:
		return amount
	case heal:
		return 0
	}
	return clamp(max(int(before.HP)-int(after.HP), 0) + max(int(before.Temp)-int(after.Temp), 0))
}

// SaveDC is the DC of the save the damage taken asks of a concentrating creature, 0 when none was taken.
func SaveDC(taken int32) int32 {
	if taken <= 0 {
		return 0
	}
	return clamp(combat.ConcentrationDC(int(taken)))
}

// Asked is what a change of hit points asked of a concentration, as its event keeps it, so that a retry of the change
// answers the same DC: the DC and, for a spell cast outside a combat, its cast.
type Asked struct {
	DC     int32  `json:"concentration_dc,omitempty"`
	CastID string `json:"cast_id,omitempty"`
}

// IsDown says whether the vitals are of a character at 0 hit points.
func IsDown(v *playv1.CharacterVitals) bool {
	return v.GetHitPointsMax() > 0 && v.GetHitPointsCurrent() == 0
}

// SlotUsedAfter is the count of used slots after a spend or a give-back; false when a spend
// finds none free. A give-back above the total is cut to it, and never goes below 0.
func SlotUsedAfter(current, total, delta int32) (int32, bool) {
	used := current + delta
	if used > total {
		if delta >= 0 {
			return 0, false
		}
		used = total
	}
	return max(used, 0), true
}
