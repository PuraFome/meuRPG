package characters

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Which attacks never fit keeps main's rule (#1034, D7), whatever a new NPC's sheet gets: statattacks.go may not ask
// the function that fills a sheet, or a change to it would take away attacks of sheets saved already.
func TestNeverFitDoesNotAskWhatFillsANewSheet(t *testing.T) {
	t.Parallel()
	file, err := parser.ParseFile(token.NewFileSet(), "statattacks.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			switch id.Name {
			case "basicAttackOf", "validDie", "maxDamageDiceCount", "npcSheetFromCreature":
				t.Errorf("statattacks.go uses %s: main's rule has a function of its own", id.Name)
			}
		}
		return true
	})
}

// Main's rule: a weapon or spell attack with a damage type, one to 20 dice of a d4 to a d12.
func TestSavedSheetHeld(t *testing.T) {
	t.Parallel()
	with := func(edit func(*rules.Attack)) rules.Attack {
		a := rules.Attack{Kind: "weapon", DamageType: "damage-type:slashing", DamageDice: rules.DiceFormula{Count: 1, Sides: 8}}
		edit(&a)
		return a
	}
	for name, tc := range map[string]struct {
		a    rules.Attack
		want bool
	}{
		"a weapon":       {with(func(*rules.Attack) {}), true},
		"a spell":        {with(func(a *rules.Attack) { a.Kind = "spell" }), true},
		"flat":           {with(func(a *rules.Attack) { a.DamageDice = rules.DiceFormula{Bonus: 1} }), false},
		"no damage type": {with(func(a *rules.Attack) { a.DamageType = "" }), false},
		"a d20":          {with(func(a *rules.Attack) { a.DamageDice.Sides = 20 }), false},
		"21 dice":        {with(func(a *rules.Attack) { a.DamageDice.Count = 21 }), false},
	} {
		if got := savedSheetHeld(tc.a); got != tc.want {
			t.Errorf("%s: held = %v, want %v", name, got, tc.want)
		}
	}
}
