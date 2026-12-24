package statblock

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// optionOf is the turn option of an attack with the key and the damage of the action of that key.
func optionOf(t *testing.T, c *rules.Content, key, action string) *rulesv1.AttackOption {
	t.Helper()
	plan, ok := c.MonsterActionPlan(action)
	if !ok {
		t.Fatalf("no action %s", action)
	}
	d := plan.Damage[0]
	return &rulesv1.AttackOption{Attack: &rulesv1.Attack{
		Key: key, DamageTypeKey: d.TypeKey,
		DamageDice: &rulesv1.DiceFormula{Count: conv.Int32(d.Dice.Count), Sides: conv.Int32(d.Dice.Sides), Bonus: conv.Int32(d.Dice.Bonus)},
	}}
}

const (
	longsword = "monster:hobgoblin#longsword"
	swarm     = "monster:swarm-of-rats#bites"
	javelin   = "monster:bugbear#javelin"
	two       = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS
	half      = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_HALF_HIT_POINTS
	first     = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_UNSPECIFIED
)

// figured is one attack line, of the monster and the action, after Figures wrote on it.
type figured struct {
	monster, key, action string
	sheet                []link.Attack
	halfHP               bool
	edit                 func(*rulesv1.Attack)
}

func (f figured) line(t *testing.T) *rulesv1.Attack {
	t.Helper()
	c := srd(t)
	p, _ := c.MonsterPlan(f.monster)
	o := optionOf(t, c, f.key, f.action)
	if f.edit != nil {
		f.edit(o.Attack)
	}
	Figures(&rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{o}}, nil, p, f.sheet, State{HalfHP: f.halfHP})
	return o.GetAttack()
}

// A spear with a grip of two hands kept is thrown with the dice of one: the line says them and the targets past its
// melee reach are marked, as for a thrown figure.
func TestFigures_AThrowOfAWeaponWithAGrip(t *testing.T) {
	t.Parallel()
	const spear = "monster:guard#spear"
	c := srd(t)
	p, _ := c.MonsterPlan("monster:guard")
	sheet := []link.Attack{{Key: spear, Melee: true, ReachFt: 5, RangeFt: 20, LongRangeFt: 60}}
	o := optionOf(t, c, spear, spear)
	near, far := &playv1.TargetInReach{DistanceFt: proto.Int32(5)}, &playv1.TargetInReach{DistanceFt: proto.Int32(10)}
	targets := []*playv1.AttackTargets{{AttackKey: spear, Targets: []*playv1.TargetInReach{near, far}}}
	Figures(&rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{o}}, targets, p, sheet, State{Chosen: []string{"two_hands:" + spear}})
	at := o.GetAttack()
	thrown := at.GetAppFigure()
	if thrown.GetKind() != rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_THROWN || thrown.GetDamage() != "1d6+1" || at.GetFigureInForce().GetKind() != two {
		t.Errorf("a spear kept in two hands: %v", at)
	}
	if near.GetThrownFigure() || !far.GetThrownFigure() {
		t.Errorf("thrown marks = %v at 5 ft and %v at 10 ft", near.GetThrownFigure(), far.GetThrownFigure())
	}
}

func srd(t *testing.T) *rules.Content {
	t.Helper()
	c, err := rules.LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// noFigure says the line has nothing of the figures.
func noFigure(at *rulesv1.Attack) bool {
	return len(at.GetFigures()) == 0 && at.GetFigureInForce() == nil && at.GetAppFigure() == nil
}

func TestFigures_AChoiceOfTheMaster(t *testing.T) {
	t.Parallel()
	at := figured{monster: "monster:hobgoblin", key: longsword, action: longsword}.line(t)
	f := at.GetFigures()
	if len(f) != 2 || at.GetAppFigure() != nil {
		t.Fatalf("a grip: %v", at)
	}
	got := []any{f[0].GetKind(), f[1].GetKind(), f[1].GetDamage(), at.GetFigureInForce().GetDamage()}
	if want := []any{first, two, "1d10+1", "1d8+1"}; !slices.Equal(got, want) {
		t.Errorf("a grip: %v, want %v", got, want)
	}
}

// An attack of the sheet is found by its name.
func TestFigures_ASheetsAttack(t *testing.T) {
	t.Parallel()
	a, ok := srd(t).MonsterActionPlan(longsword)
	if !ok {
		t.Fatal("no longsword")
	}
	sheet := []link.Attack{{Key: "basic:0", Name: a.NamePT}}
	if at := (figured{monster: "monster:hobgoblin", key: "basic:0", action: longsword, sheet: sheet}).line(t); len(at.GetFigures()) != 2 {
		t.Errorf("a sheet's attack: %v", at)
	}
}

// One the master changed has none.
func TestFigures_AChangedAttackHasNone(t *testing.T) {
	t.Parallel()
	edit := func(a *rulesv1.Attack) { a.DamageDice.Bonus = 4 }
	if at := (figured{monster: "monster:hobgoblin", key: longsword, action: longsword, edit: edit}).line(t); !noFigure(at) {
		t.Errorf("a changed attack: %v", at)
	}
}

func TestFigures_ASwarm(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		half bool
		kind rulesv1.DamageFigureKind
		dice string
	}{{false, first, "2d6"}, {true, half, "1d6"}} {
		at := figured{monster: "monster:swarm-of-rats", key: swarm, action: swarm, halfHP: tc.half}.line(t)
		got := []any{len(at.GetFigures()), at.GetAppFigure().GetKind(), at.GetAppFigure().GetDamage(), at.GetFigureInForce().GetDamage()}
		if want := []any{0, tc.kind, tc.dice, tc.dice}; !slices.Equal(got, want) {
			t.Errorf("a swarm, half %v: %v, want %v", tc.half, got, want)
		}
	}
}

// A throw depends on the target.
func TestFigures_AThrow(t *testing.T) {
	t.Parallel()
	at := figured{monster: "monster:bugbear", key: javelin, action: javelin}.line(t)
	other := at.GetAppFigure()
	if len(at.GetFigures()) != 0 || at.GetFigureInForce().GetDamage() != "2d6+2" ||
		other.GetKind() != rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_THROWN || other.GetDamage() != "1d6+2" || other.GetDamageDice().GetCount() != 1 {
		t.Errorf("a throw: %v", at)
	}
}
