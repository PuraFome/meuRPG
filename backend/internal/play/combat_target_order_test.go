package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// sidedFight is a party of two and two enemies that alternate in the order of the fight.
func sidedFight() []playdb.Combatant {
	at := func(id, kind, side string) playdb.Combatant {
		return playdb.Combatant{ID: id, Label: id, Kind: kind, Side: side}
	}
	return []playdb.Combatant{
		at("p1", kindPlayer, "party"), at("g1", kindNPC, "enemy"), at("p2", kindPlayer, "party"), at("g2", kindNPC, "enemy"),
	}
}

func listedIDs(list []*playv1.TargetInReach) []string {
	var out []string
	for _, tg := range list {
		out = append(out, tg.GetCombatantId())
	}
	return out
}

func resourceIDs(list []*playv1.ResourceTarget) []string {
	var out []string
	for _, tg := range list {
		out = append(out, tg.GetTarget().GetCombatantId())
	}
	return out
}

func wantIDs(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// Every list of targets shows the other side of who acts first, then their own, each in the order of the fight (#2050). An
// attack of a weapon or of a creature's action leaves the attacker out; a spell attack and a spell list the caster. No database.
func TestTargetListsPutTheOtherSideFirst(t *testing.T) {
	t.Parallel()
	cs := sidedFight()
	p1, g1 := cs[0], cs[1]
	v := combatViewer{master: true}
	board := grid.Terrain{}
	theatre := playdb.Encounter{Mode: modeTheatre}
	weapon := targetScope{theatre: true}
	wantIDs(t, "a weapon of p1", listedIDs(targetsFor(board, cs, p1, v, 5, weapon)), "g1", "g2", "p2")
	wantIDs(t, "a weapon or an action of g1", listedIDs(targetsFor(board, cs, g1, v, 5, weapon)), "p1", "p2", "g2")
	wantIDs(t, "a spell attack of p1", listedIDs(targetsFor(board, cs, p1, v, 5, targetScope{theatre: true, ownCaster: true})), "g1", "g2", "p1", "p2")

	spell := link.Spell{Key: "spell:x", RangeKind: rules.RangeRanged, RangeFt: 30}
	wantIDs(t, "a spell of p1", listedIDs(spellTargetList(board, cs, p1, v, spell, true)), "g1", "g2", "p1", "p2")
	wantIDs(t, "a spell of g1", listedIDs(spellTargetList(board, cs, g1, v, spell, true)), "p1", "p2", "g1", "g2")

	var contest []string
	for _, tg := range contestTargets(theatre, cs, p1, v, 5) {
		contest = append(contest, tg.GetCombatantId())
	}
	wantIDs(t, "a grapple of p1", contest, "g1", "g2", "p2")

	scene := featureScene{enc: theatre, cs: cs, who: p1, v: v}
	wantIDs(t, "a feature of p1", resourceIDs(scene.candidates(link.FeatureUse{})), "g1", "g2", "p1", "p2")
	wantIDs(t, "Lay on Hands of p1", resourceIDs(layOnHandsTargets(board, cs, p1, v, true).GetTargets()), "p1", "g1", "g2", "p2")
	wantIDs(t, "Bardic Inspiration of p1", resourceIDs(bardicInspirationTargets(board, cs, p1, v, theatre).GetTargets()), "g1", "g2", "p2")

	if want := sidedFight(); !slices.EqualFunc(cs, want, func(a, b playdb.Combatant) bool { return a.ID == b.ID }) {
		t.Errorf("the lists changed the order of the fight: %v", cs)
	}
}

// firstAttackList are the labels of the first attack's targets u reads for the combatant.
func (a *armed) firstAttackList(t *testing.T, u *user, e *playv1.Encounter, label string) []string {
	t.Helper()
	lists := a.mustOptions(t, u, e, label).GetAttackTargets()
	if len(lists) == 0 {
		t.Fatalf("%s has no attack list", label)
	}
	var out []string
	for _, tg := range lists[0].GetTargets() {
		out = append(out, tg.GetLabel())
	}
	return out
}

// wantBySide is the labels of the order of the fight the list of who must show: the other side, then who's own, without who.
func (a *armed) wantBySide(t *testing.T, who string) []string {
	t.Helper()
	e := a.get(t, a.master)
	side := byLabel(t, e, who).GetSide()
	var foes, own []string
	for _, c := range e.GetCombatants() {
		switch {
		case c.GetLabel() == who:
		case c.GetSide() != side:
			foes = append(foes, c.GetLabel())
		default:
			own = append(own, c.GetLabel())
		}
	}
	return append(foes, own...)
}

// wantListsBySide checks Toren's list, read by his player, and a goblin's, read by the master.
func (a *armed) wantListsBySide(t *testing.T, e *playv1.Encounter, when string) {
	t.Helper()
	toren, goblin := a.firstAttackList(t, a.caio, e, "Toren"), a.firstAttackList(t, a.master, e, "Goblin 1")
	if !slices.Equal(toren, a.wantBySide(t, "Toren")) || !slices.Equal(goblin, a.wantBySide(t, "Goblin 1")) {
		t.Errorf("%s: Toren = %v, Goblin 1 = %v; want the other side first, each in the order", when, toren, goblin)
	}
	if !slices.Equal(toren[:2], []string{"Goblin 1", "Goblin 2"}) {
		t.Errorf("%s: Toren's first rows = %v, want the goblins", when, toren[:2])
	}
}

// A creature summoned between two rounds does not move an enemy's row (#2050). It needs the database.
func TestIssue2050_TheTargetListKeepsTheEnemiesRowsAcrossRounds(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId(), Count: 2}},
		npcRolls: []int{2, 1},
		players:  map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12},
		reveal:   []string{"Goblin 1", "Goblin 2"},
		theatre:  true,
	})
	a.wantListsBySide(t, e, "round 1")
	a.toSalvia(t, e)
	if _, err := a.summonWolves(t, a.bia, e, 14); err != nil {
		t.Fatalf("Conjurar Animais error = %v", err)
	}
	a.passToNextRound(t)
	a.wantListsBySide(t, e, "round 2, after the summon")
}
