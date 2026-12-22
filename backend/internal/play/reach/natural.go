package reach

import (
	"slices"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// reachWeaponWords name a weapon with the reach property (SRD 5.1) in one word: the English key of a stat block's attack,
// or its Portuguese name. "Lança" alone is the spear.
var reachWeaponWords = []string{"glaive", "halberd", "lance", "pike", "whip", "alabarda", "chicote"}

// reachWeaponPhrases name the two of them whose Portuguese name has "lança" in it: the lance and the pike.
var reachWeaponPhrases = []string{"lança de montaria", "lança longa"}

// reachWeapon says an attack is made with a reach weapon, by the slug of its key ("monster:oni#glaive") or by its name,
// which is all an NPC's basic sheet has.
func reachWeapon(a link.Attack) bool {
	_, slug, _ := strings.Cut(a.Key, "#")
	name := strings.ToLower(a.Name)
	words := append(strings.FieldsFunc(slug, func(r rune) bool { return r == '-' }), strings.Fields(name)...)
	return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(reachWeaponWords, w) }) ||
		slices.ContainsFunc(reachWeaponPhrases, func(p string) bool { return strings.Contains(name, p) })
}

// Natural is the reach of a creature's grapple and shove, in feet, never under 5 (SRD 5.1, "Grappling": the target must
// be within your reach). A character reaches as its unarmed strike does; a creature or a beast form, as the longest of its melee attacks,
// reach weapons apart: the grapple uses a free hand or a part of the body, not the weapon.
func Natural(sheet link.Sheet) int {
	if i := slices.IndexFunc(sheet.Attacks, func(a link.Attack) bool { return a.Key == rules.UnarmedStrikeKey }); i >= 0 {
		return AttackMelee(sheet.Attacks[i])
	}
	ft := TouchFt
	for _, a := range sheet.Attacks {
		if Opportunity(a) && !reachWeapon(a) {
			ft = max(ft, AttackMelee(a))
		}
	}
	return ft
}

// Past is how many feet dist is beyond the natural reach of the sheet, 0 within it.
func Past(sheet link.Sheet, dist int32) int32 {
	return max(dist-conv.Int32(Natural(sheet)), 0)
}
