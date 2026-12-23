package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// conditionWriters are the functions of play that write a combatant's conditions. Whoever adds a condition goes
// through putConditions (or calls loseToIncapacity after writing): a creature that is incapacitated loses its
// concentration (SRD 5.1). The others only take conditions away, give ones that do not incapacitate, or put back what
// an undo saved.
var conditionWriters = []string{
	"combat_concentration.go:putConditions", // the write that ends the concentration
	"lasting_effects.go:refreshOne",         // calls loseToIncapacity
	// Grappled, prone, blinded and deafened: none incapacitates.
	"combat_contests.go:applyGrapple",
	"combat_contests.go:shoveKnocksProne",
	"combat_contests_core.go:setConditionsOf",
	"combat_mount_save_roll.go:dropRiderOf",
	"combat_riders.go:riderKnocksProne",
	"familiarsight.go:setConditions",
	"familiarsight.go:sightStart",
	// They only take conditions away.
	"combat_contests.go:releaseHold",
	"combat_resources.go:layOnHandsEffect",
	"combat_standup.go:standUpWrite",
	"combat_states.go:endConditionSources",
	"familiarsight.go:endCombatSights",
	"familiarsight.go:endSight",
	"familiarsight.go:sightStop",
	"lasting_effects_rpc.go:endLooseCondition",
	// They put back what an undo saved.
	"combat_traps.go:putBackConditions",
	"combat_undo_kinds.go:setConditionsBack",
	"familiarsight.go:sightUndo",
}

var conditionWrites = []string{"SetCombatantConditions", "SetCombatantEffectState", "setConditions", "setConditionsOf"}

// TestConditionWritesGoThroughPutConditions: a new function that writes a combatant's conditions is named above, after
// its writer said what happens to the concentration.
func TestConditionWritesGoThroughPutConditions(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(backendRoot, "internal", "play", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("find the files of play: %d files, error = %v", len(files), err)
	}
	found := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && writesConditions(fn) {
				found[filepath.Base(file)+":"+fn.Name.Name] = true
			}
		}
	}
	got := slices.Sorted(maps.Keys(found))
	want := slices.Sorted(slices.Values(conditionWriters))
	if !slices.Equal(got, want) {
		t.Errorf("the functions of play that write conditions are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// writesConditions says whether the function calls one of conditionWrites.
func writesConditions(fn *ast.FuncDecl) bool {
	writes := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			switch f := call.Fun.(type) {
			case *ast.Ident:
				writes = writes || slices.Contains(conditionWrites, f.Name)
			case *ast.SelectorExpr:
				writes = writes || slices.Contains(conditionWrites, f.Sel.Name)
			}
		}
		return true
	})
	return writes
}
