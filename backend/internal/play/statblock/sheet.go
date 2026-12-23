package statblock

import "github.com/PuraFome/meuRPG/backend/internal/play/link"

// ActionName is the name of the key among the attacks, the actions and the feature
// actions of a sheet, in that order; found says the sheet has the key.
func ActionName(sheet link.Sheet, key string) (name string, found bool) {
	for _, a := range sheet.Attacks {
		if a.Key == key {
			return a.Name, true
		}
	}
	for _, a := range sheet.Actions {
		if a.Key == key {
			return a.Name, true
		}
	}
	for _, a := range sheet.FeatureActions {
		if a.Key == key {
			return a.Name, true
		}
	}
	return "", false
}

// LightMelee counts the light melee weapons the sheet carries, one per weapon.
func LightMelee(sheet link.Sheet) int {
	n := 0
	for _, a := range sheet.Attacks {
		if a.Melee && a.Light && !a.Spell {
			n++
		}
	}
	return n
}
