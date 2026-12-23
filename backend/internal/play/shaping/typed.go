package shaping

import (
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/platform/names"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// SummonNames reads the names a casting gives its creatures: none, or one for
// each, each 1 to 40 characters on one line (a blank one takes the creature's
// name).
func SummonNames(raw []string, n int) ([]string, error) {
	if len(raw) == 0 {
		return make([]string, n), nil
	}
	if len(raw) != n {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("summon.names must be empty or have one name for each creature"))
	}
	out := make([]string, n)
	for i, r := range raw {
		if r == "" {
			continue
		}
		name, err := names.Clean(r, 40)
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("summon.names[%d] %w", i, err))
		}
		out[i] = name
	}
	return out, nil
}

// TypedD20Faces checks the faces of a physical d20 pair: one or two, 1 to 20 each.
func TypedD20Faces(raw []int32) ([]int, error) {
	if len(raw) < 1 || len(raw) > 2 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("set roll_in_app, d20_face or d20_faces"))
	}
	out := make([]int, len(raw))
	for i, f := range raw {
		if f < 1 || f > 20 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("d20_faces must be 1 to 20 each"))
		}
		out[i] = int(f)
	}
	return out, nil
}

// RolledHitPoints says whether the monsters' hit points are rolled (not the average), and
// refuses a mode the app does not know. field names the request's field in the refusal.
func RolledHitPoints(mode playv1.MonsterHitPoints, field string) (bool, error) {
	switch mode {
	case playv1.MonsterHitPoints_MONSTER_HIT_POINTS_UNSPECIFIED, playv1.MonsterHitPoints_MONSTER_HIT_POINTS_AVERAGE:
		return false, nil
	case playv1.MonsterHitPoints_MONSTER_HIT_POINTS_ROLLED:
		return true, nil
	}
	return false, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%s is not a known mode", field))
}

// PhysicalPool takes the sum a player typed for the dice of a pool, and refuses one the dice cannot make. The cast checks it
// before a window can hold it (checkPool): the replay never meets a sum out of range.
func PhysicalPool(d link.Dice, sum int) (dice.Result, error) {
	expr := dice.Expr{Count: d.Count, Sides: d.Sides}
	roll, err := dice.Physical(expr, sum)
	if err != nil {
		return dice.Result{}, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("pool_sum must be %d to %d", expr.Count, expr.Count*expr.Sides))
	}
	return roll, nil
}

// RayRollsAlone refuses ray_rolls beside another way of rolling (others says one is set); fields are the fields the
// caller's request calls them.
func RayRollsAlone(others bool, fields string) error {
	if others {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("ray_rolls take the place of "+fields))
	}
	return nil
}

// SummonSpecs are the creatures of a choice, with their names.
func SummonSpecs(made []link.SummonedForm, given []string) []link.CreatureSpec {
	out := make([]link.CreatureSpec, len(made))
	for i, m := range made {
		out[i] = link.CreatureSpec{MonsterKey: m.MonsterKey, Name: given[i], Attack: m.Attack, CreatureType: m.CreatureType, Mount: m.Mount, MinInt: m.MinInt}
	}
	return out
}

// RestKindName names the kind of rest TakeRest and GetRestPreview take.
func RestKindName(kind playv1.RestKind) (string, error) {
	switch kind {
	case playv1.RestKind_REST_KIND_SHORT:
		return "short", nil
	case playv1.RestKind_REST_KIND_LONG:
		return "long", nil
	}
	return "", connect.NewError(connect.CodeInvalidArgument, errors.New("kind must be a short or a long rest"))
}

// PowerAttackLine is the attack line of the sheet as the weapon filter reads it.
func PowerAttackLine(a link.Attack) rules.Attack {
	line := rules.Attack{Melee: a.Melee, Properties: a.Properties, Proficient: a.Proficient}
	if a.Weapon && !a.Spell {
		line.Kind = "weapon"
	}
	return line
}

// HitConditionText is the names of the conditions a failed save gave, for the line of the save.
func HitConditionText(nameOf func(string) string, conds []string) string {
	out := make([]string, len(conds))
	for i, k := range conds {
		out[i] = nameOf(k)
	}
	return strings.Join(out, ", ")
}
