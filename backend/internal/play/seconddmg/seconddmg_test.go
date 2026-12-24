package seconddmg

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestListLeavesOutWhoMayNotBePickedAndOrdersEnemiesFirst(t *testing.T) {
	t.Parallel()
	at := func(id string, col int, edit func(*Candidate)) Candidate {
		c := Candidate{ID: id, Seen: true, Placed: true, Space: grid.Space{At: grid.Square{Col: col, Row: 0}}}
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

// A held roll is kept as JSON and run again: the faces of a roll with none (a typed sum, or the modifier alone) come back
// as an empty list, never as none at all, which the column of a pending damage refuses.
func TestAKeptRollWithNoFacesComesBackWithAnEmptyList(t *testing.T) {
	t.Parallel()
	for name, roll := range map[string]Roll{"a typed sum": {Count: 1, Sides: 8, Bonus: 3}, "the modifier alone": {Bonus: 3}} {
		res, err := roll.Typed(5, roll.Count > 0, false)
		if err != nil {
			t.Fatalf("%s: Typed() error = %v", name, err)
		}
		if roll.Count == 0 {
			if res, err = res.Roll(nil); err != nil {
				t.Fatalf("%s: Roll() error = %v", name, err)
			}
		}
		raw, err := json.Marshal(res)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		var back Roll
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("%s: unmarshal: %v", name, err)
		}
		if back.Faces == nil {
			t.Errorf("%s: the kept roll %s comes back with no faces at all", name, raw)
		}
	}
}
