package play

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

const (
	packNameless = "Táticas de Matilha: um aliado está a 1,5 m do alvo e não está incapacitado"
	packNamed    = "Táticas de Matilha: um aliado (Visto) está a 1,5 m de Alvo e não está incapacitado"
)

// packCombatant is a combatant of the party, one square wide, on the map.
func packCombatant(id, label string, col, row int32, hidden bool) playdb.Combatant {
	c := spaceFighter(id, "medium", col, row)
	c.Label, c.Side, c.Hidden = label, "party", hidden
	return c
}

// packTexts are the sentences a reader gets for the bite of a creature with Pack Tactics, and the roll's mode.
func packTexts(t *testing.T, v combatViewer, allies []playdb.Combatant) ([]string, combat.RollMode) {
	t.Helper()
	owner := "owner"
	attacker := packCombatant("attacker", "Lobo", 5, 5, false)
	attacker.UserID = &owner
	target := packCombatant("target", "Alvo", 6, 5, false)
	target.Side = "enemy"
	facts := modeFacts{cs: append([]playdb.Combatant{attacker, target}, allies...)}
	shape := attackShape{Melee: true, Weapon: true, RangeFt: meleeReachFt, MeleeReachFt: meleeReachFt}
	names := func(k string) string { return k }
	got := facts.attackMode(attacker, target, link.Traits{PackTactics: true}, shape, true, v, names)
	var texts []string
	for _, src := range got.Shown {
		texts = append(texts, src.GetTextPt())
	}
	return texts, got.Mode
}

// The sentence of Pack Tactics names the first ally in the order that its reader sees; the master and the
// attacker's player read the one with no name. With no ally in sight a player reads "Outra fonte". The mode is the roll's for every reader.
func TestPackTacticsNamesTheAllyItsReaderSees(t *testing.T) {
	t.Parallel()
	seen := packCombatant("seen", "Visto", 7, 5, false)
	hidden := packCombatant("hidden", "Oculto", 6, 4, true)
	far := packCombatant("far", "Longe", 7, 6, false)
	for name, tc := range map[string]struct {
		allies []playdb.Combatant
		unseen string
		// other is what another player reads, self what the attacker's player and the master read.
		other, self []string
		// ownerSees says the attacker's player sees an ally there; without one they read what another player does.
		ownerSees bool
	}{
		"a hidden ally first":  {allies: []playdb.Combatant{hidden, seen}, other: []string{packNamed}, self: []string{packNameless}, ownerSees: true},
		"a hidden ally after":  {allies: []playdb.Combatant{seen, hidden}, other: []string{packNamed}, self: []string{packNameless}, ownerSees: true},
		"no hidden ally":       {allies: []playdb.Combatant{seen}, other: []string{packNamed}, self: []string{packNameless}, ownerSees: true},
		"an unseen ally first": {allies: []playdb.Combatant{far, seen}, unseen: "far", other: []string{packNamed}, self: []string{packNameless}, ownerSees: true},
		"only a hidden ally":   {allies: []playdb.Combatant{hidden}, other: []string{"Outra fonte: vantagem"}, self: []string{packNameless}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			unseen := map[string]bool{tc.unseen: true}
			owners := tc.self
			if !tc.ownerSees {
				owners = tc.other
			}
			for reader, want := range map[string]struct {
				v     combatViewer
				texts []string
			}{
				"another player":      {combatViewer{userID: "other", unseen: unseen}, tc.other},
				"the attacker player": {combatViewer{userID: "owner", unseen: unseen}, owners},
				"the master":          {combatViewer{master: true}, tc.self},
			} {
				texts, mode := packTexts(t, want.v, tc.allies)
				if !slices.Equal(texts, want.texts) || mode != combat.ModeAdvantage {
					t.Errorf("%s reads %q with mode %v, want %q with advantage", reader, texts, mode, want.texts)
				}
			}
		})
	}
}
