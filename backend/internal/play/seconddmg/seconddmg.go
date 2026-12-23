// Package seconddmg is the second creature of a weapon cantrip (#868): who may be picked beside a hit's target, what it takes
// and the roll of it, over plain values.
package seconddmg

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PartKey is the key of the typed sum of a physical roll of the second damage.
const PartKey = "second"

// Take reads the typed sum of the second damage out of the typed parts: the sum, whether it is there, and the other
// parts. The parts it is given are not changed: another try of the same call reads them again.
func Take(byPart map[string]int) (sum int, has bool, rest map[string]int) {
	sum, has = byPart[PartKey]
	rest = maps.Clone(byPart)
	delete(rest, PartKey)
	return sum, has, rest
}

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

// Die is one damage die a minimum raised: its place among the dice, what it showed and what it counts as. It is kept
// with the roll, and read back.
type Die struct {
	Index int32 `json:"i"`
	Face  int32 `json:"face"`
	To    int32 `json:"to"`
	// SourceKey is the table feature whose minimum raised the die.
	SourceKey string `json:"source_key,omitempty"`
}

// Reroll is one damage die a rule rolled again: its place among the dice, what it showed and what came up.
type Reroll struct {
	Index int32 `json:"i"`
	From  int32 `json:"from"`
	To    int32 `json:"to"`
	// SourceKey is the feature of the table that rolled the die again; empty for Great Weapon Fighting.
	SourceKey string `json:"source_key,omitempty"`
}

// Roll is the second damage of one roll: what was picked, the dice and how they came up. A held roll keeps it, and the
// event of the roll keeps it with the pending damage it opened.
type Roll struct {
	// Pending is the second creature's own pending damage, once it is written.
	Pending string `json:"pending_id,omitempty"`
	Target  string `json:"target_id"`
	// Hidden says the creature was hidden when it was rolled: a player never reads of it, even after a reveal.
	Hidden     bool   `json:"hidden,omitempty"`
	Count      int32  `json:"dice_count,omitempty"`
	Sides      int32  `json:"dice_sides,omitempty"`
	Bonus      int32  `json:"modifier,omitempty"`
	DamageType string `json:"damage_type"`
	// Faces is kept even when empty: the column of a pending damage refuses a list that is none.
	Faces []int32 `json:"faces"`
	// Total is never below 0.
	Total    int32 `json:"total"`
	Physical bool  `json:"physical,omitempty"`
	// Counted are the dice a minimum raised.
	Counted []Die `json:"counted,omitempty"`
	// Rerolled are the dice a reroll rule of the table rolled again.
	Rerolled []Reroll `json:"rerolled,omitempty"`
	// Fogged and SeenBy are who saw the creature when it was rolled, on a map with the fog of war: apart from who saw
	// the hit's target.
	Fogged bool     `json:"fogged,omitempty"`
	SeenBy []string `json:"seen_by,omitempty"`
}

// Is says the pending damage is the second creature's; a nil roll has none.
func (r *Roll) Is(pending string) bool { return r != nil && r.Pending == pending }

// Typed checks the typed sum of a physical roll and keeps its dice as they came: it is taken with dice to roll by hand,
// and only then. Its errors are for the caller's request.
func (r Roll) Typed(sum int, has, inApp bool) (Roll, error) {
	expr := r.Expr()
	if (!inApp && expr.Count > 0) != has {
		return r, ErrSum
	}
	if !has {
		return r, nil
	}
	res, err := dice.Physical(expr, sum)
	if err != nil {
		return r, fmt.Errorf("the typed sum of %q must be %d to %d", PartKey, expr.Count, expr.Count*expr.Sides)
	}
	return r.With(res), nil
}

// ErrSum refuses a typed "second" sum that is missing or has no place.
var ErrSum = errors.New(`typed_parts takes the "second" sum with a second creature and a physical roll, and only then`)

// Roll is the roll with its dice rolled in the app.
func (r Roll) Roll(roller dice.Roller) (Roll, error) {
	expr := r.Expr()
	res := dice.Result{Expr: expr, Modifier: expr.Modifier, Total: expr.Modifier}
	if expr.Count > 0 {
		var err error
		if res, err = dice.Roll(roller, expr); err != nil {
			return r, fmt.Errorf("roll the second damage: %w", err)
		}
	}
	return r.With(res), nil
}

// Expr is the dice of the roll, with the casting modifier.
func (r Roll) Expr() dice.Expr {
	return dice.Expr{Count: int(r.Count), Sides: int(r.Sides), Modifier: int(r.Bonus)}
}

// With is the roll with what the dice gave.
func (r Roll) With(res dice.Result) Roll {
	r.Faces = make([]int32, len(res.Faces))
	for i, f := range res.Faces {
		r.Faces[i] = conv.Int32(f)
	}
	r.Total, r.Physical = int32(min(max(res.Total, 0), math.MaxInt32)), res.Physical
	return r
}

// Reroll rolls once more each die the app rolled that shows atMost or lower, and keeps the new face. count works out what
// the dice count as after. It says whether any die was rolled again; a roll that is none, or typed, is left as it is.
func (r *Roll) Reroll(roller dice.Roller, atMost int, source string, count func([]int32) (int32, []Die)) (bool, error) {
	if r == nil || r.Physical {
		return false, nil
	}
	changed := false
	for i, face := range r.Faces {
		if int(face) > atMost {
			continue
		}
		n, err := roller.Roll(int(r.Sides))
		if err != nil {
			return false, fmt.Errorf("reroll the second damage: %w", err)
		}
		to := conv.Int32(n)
		r.Rerolled = append(r.Rerolled, Reroll{Index: int32(i), From: face, To: to, SourceKey: source})
		r.Faces[i], changed = to, true
	}
	if changed {
		sum, counted := count(r.Faces)
		r.Total, r.Counted = max(sum+r.Bonus, 0), counted
	}
	return changed, nil
}

// RerolledProto are the dice rolled again, as a line shows them.
func (r Roll) RerolledProto() []*playv1.Reroll {
	var out []*playv1.Reroll
	for _, d := range r.Rerolled {
		out = append(out, &playv1.Reroll{Index: d.Index, From: d.From, To: d.To, SourceKey: d.SourceKey})
	}
	return out
}
