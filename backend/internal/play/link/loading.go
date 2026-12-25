package link

import "github.com/PuraFome/meuRPG/backend/internal/rules/combat"

// loadingLine is what the loading property reads of an attack line.
func loadingLine(a Attack) combat.LoadingLine {
	return combat.LoadingLine{Key: a.Key, Weapon: a.WeaponKey, Ammunition: a.Ammunition, Properties: a.Properties}
}

// LoadingSpent says the weapon of the attack shot all it may in the present action (combat.LoadingSpent).
func (s Sheet) LoadingSpent(a Attack, shots []combat.Shot) bool {
	lines := make([]combat.LoadingLine, len(s.Attacks))
	for i, each := range s.Attacks {
		lines[i] = loadingLine(each)
	}
	return combat.LoadingSpent(lines, loadingLine(a), shots)
}
