// Package seconddmg is the second creature of a weapon cantrip (#868): who may be picked beside a hit's target, what it takes
// and the roll of it, over plain values.
package seconddmg

import (
	"math"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PartKey is the key of the typed sum of a physical roll of the second damage.
const PartKey = "second"

// Candidate is a combatant as the list judges it: whether the viewer of the list sees it, and where it stands.
type Candidate struct {
	ID, Label              string
	Ally, Player           bool
	Attacker, Target       bool
	Defeated, Seen, Placed bool
	Square                 grid.Square
}

// Field is the combat the list is made on. Theatre is a combat without a map: there is no distance and no wall.
type Field struct {
	Theatre  bool
	Terrain  grid.Terrain
	Target   grid.Square
	Placed   bool // the target stands on a square
	WithinFt int
}

// List is who may take the second damage: the standing creatures the viewer sees, other than the attacker and the target,
// within reach of the target with no wall between. Enemies first, then allies, each in the order given (the fight's). A
// creature left out leaves no trace.
func List(f Field, cs []Candidate) []*playv1.SecondCreature {
	var out []*playv1.SecondCreature
	for _, c := range cs {
		if c.Attacker || c.Target || c.Defeated || !c.Seen || !f.near(c) {
			continue
		}
		out = append(out, &playv1.SecondCreature{CombatantId: c.ID, Label: c.Label, Ally: c.Ally, Player: c.Player})
	}
	slices.SortStableFunc(out, func(x, y *playv1.SecondCreature) int {
		switch {
		case x.Ally == y.Ally:
			return 0
		case x.Ally:
			return 1
		}
		return -1
	})
	return out
}

func (f Field) near(c Candidate) bool {
	if f.Theatre {
		return true
	}
	return f.Placed && c.Placed && grid.RangeFt(f.Target, c.Square) <= f.WithinFt &&
		f.Terrain.CoverBetween(f.Target, c.Square, nil) != grid.CoverTotal
}

// Listed says the combatant is on the list.
func Listed(list []*playv1.SecondCreature, id string) bool {
	return slices.ContainsFunc(list, func(c *playv1.SecondCreature) bool { return c.GetCombatantId() == id })
}

// Roll is the second damage of one roll: what was picked, the dice and how they came up. A held roll keeps it, and the
// event of the roll keeps it with the pending damage it opened.
type Roll struct {
	// Pending is the second creature's own pending damage, once it is written.
	Pending string `json:"pending_id,omitempty"`
	Target  string `json:"target_id"`
	// Hidden says the creature was hidden when it was rolled: a player never reads of it, even after a reveal.
	Hidden     bool    `json:"hidden,omitempty"`
	Count      int32   `json:"dice_count,omitempty"`
	Sides      int32   `json:"dice_sides,omitempty"`
	Bonus      int32   `json:"modifier,omitempty"`
	DamageType string  `json:"damage_type"`
	Faces      []int32 `json:"faces,omitempty"`
	// Total is never below 0.
	Total    int32 `json:"total"`
	Physical bool  `json:"physical,omitempty"`
}

// Expr is the dice of the roll, with the casting modifier.
func (r Roll) Expr() dice.Expr {
	return dice.Expr{Count: int(r.Count), Sides: int(r.Sides), Modifier: int(r.Bonus)}
}

// With is the roll with what the dice gave.
func (r Roll) With(res dice.Result) Roll {
	r.Faces = make([]int32, len(res.Faces))
	for i, f := range res.Faces {
		r.Faces[i] = int32(f) //nolint:gosec // a die face
	}
	r.Total, r.Physical = int32(min(max(res.Total, 0), math.MaxInt32)), res.Physical //nolint:gosec // clamped
	return r
}
