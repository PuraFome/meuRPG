package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who hovers comes from the stat block (#1229). The column is what a combat keeps. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

func (a *armed) hoversOf(t *testing.T, label string) bool {
	t.Helper()
	var hovers bool
	if err := a.h.pool.QueryRow(t.Context(), `SELECT hovers FROM combatants WHERE id = $1`, a.id(t, label)).Scan(&hovers); err != nil {
		t.Fatalf("read hovers of %s: %v", label, err)
	}
	return hovers
}

// A creature that comes with a character, and one of the bestiary, hover when their stat blocks say so.
func TestACombatKeepsWhoHovers(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	a.give(t, a.pens, "monster:air-elemental", "Vendaval")
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{2},
		players:  map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12, "Vendaval": 9},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Sálvia": {6, 5}, "Vendaval": {5, 3}},
	})
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name = "monster:invisible-stalker", 1, "Vulto"
	})
	if !a.hoversOf(t, "Vendaval") {
		t.Error("the given air elemental does not hover, want it to")
	}
	if !a.hoversOf(t, "Vulto") {
		t.Error("the invisible stalker does not hover, want it to")
	}
	if a.hoversOf(t, "Toren") {
		t.Error("Toren hovers, want not")
	}
}
