package seconddmg

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestListLeavesOutWhoMayNotBePickedAndOrdersEnemiesFirst(t *testing.T) {
	t.Parallel()
	at := func(id string, col int, edit func(*Candidate)) Candidate {
		c := Candidate{ID: id, Seen: true, Placed: true, Square: grid.Square{Col: col, Row: 0}}
		if edit != nil {
			edit(&c)
		}
		return c
	}
	cs := []Candidate{
		at("ally", 1, func(c *Candidate) { c.Ally = true }),
		at("attacker", 1, func(c *Candidate) { c.Attacker = true }),
		at("target", 0, func(c *Candidate) { c.Target = true }),
		at("down", 1, func(c *Candidate) { c.Defeated = true }),
		at("unseen", 1, func(c *Candidate) { c.Seen = false }),
		at("far", 2, nil),
		at("nowhere", 0, func(c *Candidate) { c.Placed = false }),
		at("enemy", 1, nil),
	}
	ids := func(f Field) []string {
		var out []string
		for _, c := range List(f, cs) {
			out = append(out, c.GetCombatantId())
		}
		return out
	}
	f := Field{Placed: true, WithinFt: 5}
	if got := ids(f); !slices.Equal(got, []string{"enemy", "ally"}) {
		t.Errorf("on the grid: %v, want enemy, ally", got)
	}
	f.Theatre = true
	if got := ids(f); !slices.Equal(got, []string{"far", "nowhere", "enemy", "ally"}) {
		t.Errorf("with no map: %v, want all the standing and seen", got)
	}
}
