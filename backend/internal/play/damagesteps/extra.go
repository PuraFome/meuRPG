package damagesteps

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// ExtraRefusal says why a table feature's extra damage cannot be added to a hit with the attack line,
// made at range or not, on a target that is larger than the attacker or not; empty when it can.
func ExtraRefusal(x link.ExtraDamage, a link.Attack, ranged, larger bool) string {
	switch {
	case x.Line != "" && !a.IsLineOf(x.Line) && x.LineNamePT == "": // a line the sheet's player may not read
		return "Não vale para este ataque"
	case x.Line != "" && !a.IsLineOf(x.Line):
		return "Só vale com " + x.LineNamePT
	case x.Weapon == rules.ExtraDamageMeleeWeapon && ranged:
		return "Só vale com arma corpo a corpo"
	case x.Weapon == rules.ExtraDamageRangedWeapon && !ranged:
		return "Só vale com arma à distância"
	case x.Applies == rules.ExtraDamageLargerTarget && !larger:
		return "O alvo não é maior que você"
	}
	return ""
}
