// Package resourcepool reads a character's resource pools from its vitals, and a combatant from the combat as the API says it.
package resourcepool

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Left is the points a resource has left in a character's vitals, and its key's usage.
func Left(v *playv1.CharacterVitals, key string) (left int32, found bool) {
	for _, r := range v.GetResources() {
		if r.GetKey() == key {
			return r.GetTotal() - r.GetUsed(), true
		}
	}
	return 0, false
}

// Name is the Portuguese name of the resource pool key, "" for a pool the character does not have.
func Name(v *playv1.CharacterVitals, key string) string {
	for _, r := range v.GetResources() {
		if r.GetKey() == key {
			return r.GetNamePt()
		}
	}
	return ""
}

// Recharge is when the resource pool key comes back, RECHARGE_UNSPECIFIED for a pool the character does not have.
func Recharge(v *playv1.CharacterVitals, key string) rulesv1.Recharge {
	for _, r := range v.GetResources() {
		if r.GetKey() == key {
			return r.GetRecharge()
		}
	}
	return rulesv1.Recharge_RECHARGE_UNSPECIFIED
}

// FindInEncounter finds a combatant in the combat as the caller sees it.
func FindInEncounter(e *playv1.Encounter, id string) (*playv1.Combatant, bool) {
	for _, c := range e.GetCombatants() {
		if c.GetId() == id {
			return c, true
		}
	}
	return nil, false
}

// ResourceList is the empty list of targets of an action.
func ResourceList(action string) *playv1.ResourceTargets {
	return &playv1.ResourceTargets{ActionKey: action}
}
