package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// conditionWriters are the functions of play that write a combatant's conditions. Whoever adds a condition goes
// through putConditions (or calls loseToIncapacity after writing): a creature that is incapacitated loses its
// concentration (SRD 5.1). The others only take conditions away, give ones that do not incapacitate, or put back what
// an undo saved. The number is how many writes the function makes.
var conditionWriters = map[string]int{
	"combat_condition_write.go:writeConditions": 1, // the one query of the writes below
	"combat_concentration.go:putConditions":     1, // the write that ends the concentration
	"lasting_effects.go:refreshOne":             1, // calls loseToIncapacity
	// Grappled, prone, blinded and deafened, or a second source of a condition the combatant has: none incapacitates.
	"combat_grapple_hold.go:applyGrapple":       1,
	"combat_contests_shove.go:shoveKnocksProne": 1,
	"combat_mount_save_roll.go:dropRiderOf":     1,
	"combat_riders.go:riderKnocksProne":         1,
	"combat_fall.go:fallProne":                  1,
	"combat_spells_hp.go:giveCondition":         1,
	"combat_traps.go:giveTrapConditions":        1,
	"familiarsight.go:sightStart":               1,
	// They only take conditions away.
	"combat_grapple_hold.go:releaseHold":           1,
	"combat_cure.go:cureConditions":                1,
	"combat_standup.go:standUpWrite":               1,
	"combat_states.go:endConditionSources":         1,
	"familiarsight.go:endSightConditions":          1,
	"familiarsight.go:endCombatSights":             1,
	"familiarsight.go:endSight":                    1,
	"familiarsight.go:sightStop":                   1,
	"familiarsight.go:sightUndo":                   1,
	"lasting_effects_rpc_end.go:endLooseCondition": 1,
	// They put back what an undo saved.
	"combat_condition_write.go:conditionsBack": 1,
	"combat_grapple_hold.go:giveHoldsBack":     1,
	"combat_undo_kinds.go:putBackConditions":   1,
	"combat_undo_kinds.go:setConditionsBack":   1,
	"combat_undo_turnback.go:turnBack":         1,
}

var conditionWrites = []string{"SetCombatantConditions", "SetCombatantEffectState", "writeConditions", "endSightConditions"}

// TestConditionWritesGoThroughPutConditions: a new function that writes a combatant's conditions is named above, after
// its writer said what happens to the concentration. It reads play, its subjects (playSubjects) and play/seam.
func TestConditionWritesGoThroughPutConditions(t *testing.T) {
	t.Parallel()
	found := conditionWritesOf(t, conditionFiles(t, backendRoot, playDirs(playSubjects)))
	names := slices.Concat(slices.Collect(maps.Keys(found)), slices.Collect(maps.Keys(conditionWriters)))
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if found[name] != conditionWriters[name] {
			t.Errorf("%s writes conditions %d times, the list says %d", name, found[name], conditionWriters[name])
		}
	}
}

// conditionFiles returns the Go files directly in each of the directories (playDirs), under root.
func conditionFiles(t *testing.T, root string, dirs []string) []string {
	t.Helper()
	var files []string
	for _, dir := range dirs {
		found, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*.go"))
		if err != nil || (dir == "internal/play" && len(found) == 0) {
			t.Fatalf("find the files of %s: %d files, error = %v", dir, len(found), err)
		}
		files = append(files, found...)
	}
	return files
}

// conditionKey is the name of a file in conditionWriters: its base, after its directory for a file of a subject or of
// play/seam.
func conditionKey(file string) string {
	if dir := filepath.Base(filepath.Dir(file)); dir != "play" {
		return dir + "/" + filepath.Base(file)
	}
	return filepath.Base(file)
}

// conditionWritesOf counts the writes of each function of the non-test files, by "file:function".
func conditionWritesOf(t *testing.T, files []string) map[string]int {
	t.Helper()
	found := map[string]int{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				if n := conditionWritesIn(fn); n > 0 {
					found[conditionKey(file)+":"+fn.Name.Name] = n
				}
			}
		}
	}
	return found
}

func TestConditionWritesOfASubject(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for name, src := range map[string]string{
		"internal/play/a.go":           "package play\nfunc F(q Q) { q.SetCombatantConditions() }",
		"internal/play/talk/a.go":      "package talk\nfunc F(q Q) { q.SetCombatantEffectState() }",
		"internal/play/seam/a.go":      "package seam\nfunc I(q Q) { q.SetCombatantConditions() }",
		"internal/play/talk/a_test.go": "package talk\nfunc G(q Q) { q.SetCombatantConditions() }",
		"internal/play/other/a.go":     "package other\nfunc H(q Q) { q.SetCombatantConditions() }",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := conditionWritesOf(t, conditionFiles(t, root, playDirs(map[string][]string{"talk": nil})))
	if want := map[string]int{"a.go:F": 1, "talk/a.go:F": 1, "seam/a.go:I": 1}; !maps.Equal(got, want) {
		t.Errorf("conditionWritesOf = %v, want %v", got, want)
	}
}

// conditionWritesIn counts the calls of the function to one of conditionWrites.
func conditionWritesIn(fn *ast.FuncDecl) int {
	writes := 0
	ast.Inspect(fn, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			name := ""
			switch f := call.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				name = f.Sel.Name
			}
			if slices.Contains(conditionWrites, name) {
				writes++
			}
		}
		return true
	})
	return writes
}
