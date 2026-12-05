package play

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The parts of the play scenarios' runner that need no database.

func TestPlayInitiativeFaces(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		order    []string
		bonus    map[string]int
		halfling map[string]bool
		want     map[string]int
	}{
		{"the highest faces that fall", []string{"a", "b", "c"}, map[string]int{"a": 2, "c": 5}, nil, map[string]int{"a": 20, "b": 20, "c": 14}},
		{"a halfling never gets a 1", []string{"a", "b"}, map[string]int{"a": -18}, map[string]bool{"b": true}, nil},
		{"the same total without the halfling", []string{"a", "b"}, map[string]int{"a": -18}, nil, map[string]int{"a": 20, "b": 1}},
		{"an impossible order", []string{"a", "b"}, map[string]int{"a": -19}, nil, nil},
	}
	for _, tc := range tests {
		got, err := initiativeFaces(tc.order, tc.bonus, tc.halfling)
		if (err != nil) != (tc.want == nil) || (err == nil && !mapsEqual(got, tc.want)) {
			t.Errorf("%s: faces %v, error %v; want %v", tc.name, got, err, tc.want)
		}
	}
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestPlayRefusalReason(t *testing.T) {
	t.Parallel()
	withDetail := connect.NewError(connect.CodeFailedPrecondition, errors.New("x"))
	detail, err := connect.NewErrorDetail(&playv1.EncounterBlocked{Reason: playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_PRONE})
	if err != nil {
		t.Fatal(err)
	}
	withDetail.AddDetail(detail)
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"the member of the detail": {withDetail, "not_prone"},
		"the code when no detail":  {connect.NewError(connect.CodeAborted, errors.New("x")), "aborted"},
		"an invalid argument":      {connect.NewError(connect.CodeInvalidArgument, errors.New("x")), "invalid_argument"},
	} {
		if got := refusalReason(tc.err); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestPlayWantedFields(t *testing.T) {
	t.Parallel()
	e := scenariotest.PlayExpect{
		Read: "roll", Sel: map[string]any{"who": "hero"},
		Want: map[string]json.RawMessage{"total": json.RawMessage("15"), "faces": json.RawMessage("[10]"), "outcome": json.RawMessage(`"hit"`), "absent": json.RawMessage("true")},
	}
	got := observed{"total": 15, "faces": []int32{10}, "outcome": "miss"}
	problems := wantedFields(e, got)
	if len(problems) != 2 || !strings.Contains(problems[0].text, "absent is not read") || !strings.Contains(problems[1].text, `outcome is "miss"`) {
		t.Errorf("problems %v, want the absent and the outcome", problems)
	}
}

func TestPlayEnumWord(t *testing.T) {
	t.Parallel()
	if got := enumWord(playv1.AttackOutcome_ATTACK_OUTCOME_CRITICAL_HIT, "ATTACK_OUTCOME_"); got != "critical_hit" {
		t.Errorf("enumWord = %q", got)
	}
	if got := playUpper("damage-type:slashing"); got != "SLASHING" || playUpper("advantage") != "ADVANTAGE" {
		t.Errorf("upper = %q", got)
	}
}

func TestPlayFullSheetDefaults(t *testing.T) {
	t.Parallel()
	m := scenariotest.PartyMember{Label: "hero", Setup: scenariotest.Setup{
		Classes: []scenariotest.Class{{Class: "class:fighter", Level: 1, Subclass: "subclass:x"}}, Race: "race:human", Weapons: []string{"equipment:longsword"},
		Choices: scenariotest.Choices{Features: []string{"feature:a"}, Languages: map[string][]string{"o": {"language:elvish"}}},
	}}
	f := fullSheet(m)
	if f.GetBaseScores().GetStrength() != 15 || f.GetBaseScores().GetCharisma() != 8 || f.GetBackgroundKey() != "background:acolyte" {
		t.Errorf("defaults: %v", f)
	}
	if f.GetClasses()[0].GetSubclassKey() != "subclass:x" || len(f.GetFeatureChoiceKeys()) != 2 || f.GetWeaponKeys()[0] != "equipment:longsword" {
		t.Errorf("sheet: %v", f)
	}
}

func TestPlayTakeDefaults(t *testing.T) {
	t.Parallel()
	open := &charactersv1.Choice{Missing: 2, Picked: []string{"b"}, Options: []*charactersv1.ChoiceOption{
		{Key: "a", StoredKey: "sa", ReasonPt: "no"}, {Key: "b", StoredKey: "sb"}, {Key: "c", StoredKey: "sc"}, {Key: "d", StoredKey: "sd", NeedsText: true}, {Key: "e", StoredKey: "se"},
	}}
	advisory := &charactersv1.Choice{Missing: 1, Advisory: true, Options: []*charactersv1.ChoiceOption{{Key: "x", StoredKey: "sx"}}}
	full := &charactersv1.FullSheet{}
	groups := []*charactersv1.ChoiceGroup{{Choices: []*charactersv1.Choice{open, advisory}}}
	if !takeDefaults(groups, full) || !slices.Equal(full.FeatureChoiceKeys, []string{"sc", "se"}) {
		t.Errorf("took %v", full.FeatureChoiceKeys)
	}
}

func TestPlayMonsterGroups(t *testing.T) {
	t.Parallel()
	cs := []scenariotest.Creature{{Label: "a", Monster: "monster:azer"}, {Label: "b", Basic: &scenariotest.BasicCreature{}}, {Label: "c", Monster: "monster:azer"}, {Label: "d", Monster: "monster:zombie"}}
	first, later := monsterGroups(cs)
	if len(first) != 2 || first[0].Label != "a" || first[1].Label != "d" || len(later) != 1 || later[0].Label != "c" || monstersOf(cs) != 3 {
		t.Errorf("first %v later %v", first, later)
	}
}

func TestPlayVitalsRequest(t *testing.T) {
	t.Parallel()
	if vitalsRequest(scenariotest.PartyMember{}) != nil {
		t.Error("a member with nothing to correct asks nothing")
	}
	hp := 3
	m := scenariotest.PartyMember{HP: &hp, TempHP: 2, Spent: &scenariotest.PlaySpent{
		SpellSlots: map[string]int{"1": 2}, PactSlots: 1, HitDice: map[string]int{"d10": 1}, Resources: map[string]int{"resource:ki": 1},
	}}
	r := vitalsRequest(m)
	if r.GetHitPointsCurrent() != 3 || r.GetHitPointsTemporary() != 2 || r.GetSpellSlotsUsed()[0].GetLevel() != 1 || r.GetPactSlotsUsed() != 1 ||
		r.GetResourcesUsed()[0].GetKey() != "ki" || r.GetHitDiceUsedByDie()[10] != 1 {
		t.Errorf("request %v", r)
	}
}

func TestPlayHoldsEffectsOf(t *testing.T) {
	t.Parallel()
	c, err := testRules()
	if err != nil {
		t.Fatal(err)
	}
	if holdsEffectsOf(c, "rule:no-such-row") {
		t.Error("the content holds no effects of a row that is not there")
	}
	if !holdsEffectsOf(c, "feature:rage") {
		t.Error("the content holds the effects of Rage")
	}
}

func TestPlayStrictReset(t *testing.T) {
	t.Parallel()
	r := &scriptedRoller{}
	r.queueDice(scriptedDie{20, 3}, scriptedDie{20, 4})
	_, _ = r.Roll(20)
	if got := r.strictProblems(); len(got) == 0 {
		t.Fatal("a die left over was not a problem before the reset")
	}
	r.strictReset()
	if got := r.strictProblems(); len(got) != 0 {
		t.Errorf("problems after a reset: %v", got)
	}
}

func TestPlayReadTakesOnlyItsSelectors(t *testing.T) {
	t.Parallel()
	p := &playRun{}
	err := guard(func() { p.observe(scenariotest.PlayExpect{Read: "result", Sel: map[string]any{"who": "hero"}}) })
	if err == nil || !strings.Contains(err.Error(), "takes the selectors") {
		t.Errorf("a selector the read does not take: error %v", err)
	}
	err = guard(func() { p.observe(scenariotest.PlayExpect{Read: "no_such_read", Sel: map[string]any{}}) })
	if err == nil || !strings.Contains(err.Error(), "does not read no_such_read") {
		t.Errorf("a read the table lacks: error %v", err)
	}
}

func TestPlaySelSquare(t *testing.T) {
	t.Parallel()
	col, row := selSquare(map[string]any{"at": []any{3.0, 7.0}}, "at")
	if col != 3 || row != 7 {
		t.Errorf("square = (%d, %d), want (3, 7)", col, row)
	}
	if err := guard(func() { selSquare(map[string]any{"at": "x"}, "at") }); err == nil {
		t.Error("a selector that is no square did not fail")
	}
}

func TestPlayActsLackNoneOfTheSelfTests(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"attack", "stand_up", "end_turn", "add_effect", "set_door", "hide", "death_save", "set_conditions", "adjust_vitals"} {
		if _, ok := playActs[name]; !ok {
			t.Errorf("the act %s is not in the table", name)
		}
	}
}

func TestPlayUnknownExclusions(t *testing.T) {
	t.Parallel()
	files := []scenariotest.PlayFile{{Scenarios: []scenariotest.PlayScenario{{Name: "known"}}}}
	excluded := map[string]string{"combat/known": "why", "combat/gone": "why", "map/other": "why"}
	got := unknownExclusions("combat", files, excluded)
	if len(got) != 1 || !strings.Contains(got[0], "combat/gone") {
		t.Errorf("unknownExclusions = %v, want one problem naming combat/gone", got)
	}
	if got := unknownExclusions("creatures", files, excluded); len(got) != 0 {
		t.Errorf("unknownExclusions of another family = %v, want none", got)
	}
}

// TestPlayActsHoldEveryAct has every act the format accepts, in a combat and outside one, in the runner's table.
func TestPlayActsHoldEveryAct(t *testing.T) {
	t.Parallel()
	for _, name := range slices.Concat(scenariotest.CombatActs(), scenariotest.OutsideActs()) {
		if _, ok := playActs[name]; !ok {
			t.Errorf("the act %s has no entry in playActs", name)
		}
	}
}

// TestPlayNoActIsLeftUnplayed has no act of the runner fail as one that is not played yet.
func TestPlayNoActIsLeftUnplayed(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("playact*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the act files: %v (%d)", err, len(files))
	}
	phrase := "not played" + " yet"
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), phrase) {
			t.Errorf("%s still holds an act that is %s", f, phrase)
		}
	}
}
