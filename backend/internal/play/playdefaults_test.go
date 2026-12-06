package play

import (
	"fmt"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The reads answer what the app showed or fail the scenario: a selector that names nothing, or the wrong kind of
// thing for the read, never becomes a default answer.

// failedWith runs f and returns what it failed with; any panic counts, so that a read that breaks reports itself.
func failedWith(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return guard(f)
}

// wantFailure checks that f failed with a message that holds the text.
func wantFailure(t *testing.T, name string, f func(), text string) {
	t.Helper()
	if err := failedWith(f); err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("%s: %v, want a failure with %q", name, err, text)
	}
}

func TestPlayPositionNeedsAPlacedCombatant(t *testing.T) {
	t.Parallel()
	wantFailure(t, "unplaced", func() { positionOf(&playv1.Combatant{Col: 0, Row: 0}) }, "not placed")
	got := positionOf(&playv1.Combatant{Placed: true, Col: 3, Row: 4})
	if fmt.Sprint(got["value"]) != "[3 4]" {
		t.Errorf("placed: %v, want [3 4]", got)
	}
}

func TestPlayStateFailsOnTheUnspecified(t *testing.T) {
	t.Parallel()
	wantFailure(t, "unspecified", func() { stateWord(&playv1.Combatant{}) }, "no state")
	if got := stateWord(&playv1.Combatant{State: playv1.CombatantState_COMBATANT_STATE_DOWN}); got["value"] != "down" {
		t.Errorf("down: %v", got)
	}
}

func TestPlayCountFailsOnAKeyThatIsNotTheCombatants(t *testing.T) {
	t.Parallel()
	vitals := &playv1.CharacterVitals{
		SpellSlots: []*playv1.SpellSlotUsage{{Level: 1, Total: 2, Used: 1}, {Level: 2, Total: 0}},
		PactSlots:  &playv1.PactSlotUsage{},
		HitDice:    []*rulesv1.HitDice{{Faces: 8, Count: 2}},
	}
	none := &playv1.Combatant{}
	zero := &playv1.Combatant{Legendary: &playv1.LegendaryState{}}
	for name, c := range map[string]struct {
		f    func()
		text string
	}{
		"a slot level the vitals lack":    {func() { spellSlotsOf(vitals, "hero", "3") }, "no spell slots"},
		"a slot level with a total of 0":  {func() { spellSlotsOf(vitals, "hero", "2") }, "no spell slots"},
		"pact slots of a total of 0":      {func() { pactSlotsOf(vitals, "hero") }, "no pact slots"},
		"pact slots of nobody":            {func() { pactSlotsOf(&playv1.CharacterVitals{}, "hero") }, "no pact slots"},
		"a hit die size the vitals lack":  {func() { hitDiceCount(vitals, "hero", "d10") }, "no hit dice"},
		"legendary actions without data":  {func() { legendaryActionsOf(none, "foe") }, "no legendary actions"},
		"legendary actions of 0 a round":  {func() { legendaryActionsOf(zero, "foe") }, "no legendary actions"},
		"legendary resistance without it": {func() { legendaryResistanceOf(none, "foe") }, "no legendary resistance"},
		"legendary resistance of 0 a day": {func() { legendaryResistanceOf(zero, "foe") }, "no legendary resistance"},
	} {
		wantFailure(t, name, c.f, c.text)
	}
	if left, total := spellSlotsOf(vitals, "hero", "1"); left != 1 || total != 2 {
		t.Errorf("slots of level 1: %d of %d, want 1 of 2", left, total)
	}
	if left, total := hitDiceCount(vitals, "hero", "d8"); left != 2 || total != 2 {
		t.Errorf("d8: %d of %d, want 2 of 2", left, total)
	}
	live := &playv1.Combatant{Legendary: &playv1.LegendaryState{ActionsPerRound: 3, ActionsLeft: 2, ResistancePerDay: 3, ResistanceLeft: 1}}
	if left, total := legendaryActionsOf(live, "foe"); left != 2 || total != 3 {
		t.Errorf("legendary actions: %d of %d, want 2 of 3", left, total)
	}
	if left, total := legendaryResistanceOf(live, "foe"); left != 1 || total != 3 {
		t.Errorf("legendary resistance: %d of %d, want 1 of 3", left, total)
	}
}

// TestPlayCountAnswersZeroLeftWhenUsedUp checks that a used-up count still answers: left 0 of a total above 0. The
// charges and resource pins catch a guard written on what is left (`left > 0`) in chargesOf, resourceCount or
// spellSlotsOf instead of on the total.
func TestPlayCountAnswersZeroLeftWhenUsedUp(t *testing.T) {
	t.Parallel()
	vitals := &playv1.CharacterVitals{
		SpellSlots:       []*playv1.SpellSlotUsage{{Level: 1, Total: 2, Used: 2}},
		HitDice:          []*rulesv1.HitDice{{Faces: 8, Count: 2}},
		HitDiceUsedByDie: map[int32]int32{8: 2},
	}
	spent := &playv1.Combatant{Legendary: &playv1.LegendaryState{ResistancePerDay: 3, ResistanceLeft: 0, ActionsPerRound: 3, ActionsLeft: 0}}
	vitals.PactSlots = &playv1.PactSlotUsage{Total: 2, Used: 2}
	if left, total := spellSlotsOf(vitals, "hero", "1"); left != 0 || total != 2 {
		t.Errorf("slots of level 1: %d of %d, want 0 of 2", left, total)
	}
	if left, total := hitDiceCount(vitals, "hero", "d8"); left != 0 || total != 2 {
		t.Errorf("d8: %d of %d, want 0 of 2", left, total)
	}
	if left, total := pactSlotsOf(vitals, "hero"); left != 0 || total != 2 {
		t.Errorf("pact slots: %d of %d, want 0 of 2", left, total)
	}
	if left, total := legendaryActionsOf(spent, "foe"); left != 0 || total != 3 {
		t.Errorf("legendary actions: %d of %d, want 0 of 3", left, total)
	}
	if left, total := legendaryResistanceOf(spent, "foe"); left != 0 || total != 3 {
		t.Errorf("legendary resistance: %d of %d, want 0 of 3", left, total)
	}
	vitals.Resources = []*playv1.ResourceUsage{{Key: "r:rage", Total: 3, Used: 3}}
	items := []*charactersv1.SheetMagicItem{{Key: "item:wand", ChargesMax: 7, ChargesLeft: 0}}
	if left, total := chargesOf(items, "hero", "item:wand"); left != 0 || total != 7 {
		t.Errorf("spent wand: %d of %d, want 0 of 7", left, total)
	}
	if left, total := resourceCount(vitals, "hero", "r:rage"); left != 0 || total != 3 {
		t.Errorf("used rage: %d of %d, want 0 of 3", left, total)
	}
}

// TestPlayCreatureAnswersWhatTheAppDerives checks the Goblin: Strength 8 and Wisdom 8, with Stealth +6 the only listed bonus.
func TestPlayCreatureAnswersWhatTheAppDerives(t *testing.T) {
	t.Parallel()
	content, err := testRules()
	if err != nil {
		t.Fatalf("rules.LoadSRD() error = %v", err)
	}
	derived, ok := content.MonsterDerived("monster:goblin")
	if !ok {
		t.Fatal("monster:goblin is no creature of the content")
	}
	listed := &rulesv1.Creature{Skills: []*rulesv1.CreatureBonus{{Key: "skill:stealth", Bonus: 6}}}
	for name, c := range map[string]struct {
		which string
		sel   map[string]any
		want  int
	}{
		"an unlisted saving throw":   {"saving_throw", map[string]any{"ability": "str"}, -1},
		"an unlisted skill":          {"skill", map[string]any{"key": "skill:athletics"}, -1},
		"a listed skill":             {"skill", map[string]any{"key": "skill:stealth"}, 6},
		"another unlisted skill key": {"skill", map[string]any{"key": "skill:perception"}, -1},
	} {
		if got := creatureFields[c.which](listed, derived, c.sel); got != c.want {
			t.Errorf("%s: %v, want %d", name, got, c.want)
		}
	}
	wantFailure(t, "a save the derivation lacks", func() { creatureSave(rules.Derived{}, map[string]any{"ability": "str"}) }, "no saving throw")
	wantFailure(t, "a skill the derivation lacks", func() { creatureSkill(rules.Derived{}, map[string]any{"key": "skill:stealth"}) }, "no skill")
	wantFailure(t, "an unlisted sense", func() { creatureSense(listed, derived, map[string]any{"key": "darkvision"}) }, "no sense")
}

// TestPlayZoneReadNeedsACombat fails a zone read where no combat runs, before one or after one, and keeps absent inside one.
func TestPlayZoneReadNeedsACombat(t *testing.T) {
	t.Parallel()
	content, err := testRules()
	if err != nil {
		t.Fatalf("rules.LoadSRD() error = %v", err)
	}
	spirit := map[string]any{"spell": "spell:spirit-guardians"}
	before := &playRun{h: &harness{content: content}}
	wantFailure(t, "before a combat", func() { playReadZone(before, spirit) }, "needs a combat")
	running := &playRun{encID: "e1", ids: map[string]string{}}
	active := &playv1.Encounter{Status: playv1.EncounterStatus_ENCOUNTER_STATUS_ACTIVE}
	if got := running.zoneFrom(active, "spell:spirit-guardians", ""); got["absent"] != true {
		t.Errorf("inside a combat: %v, want absent", got)
	}
	over := &playv1.Encounter{Status: playv1.EncounterStatus_ENCOUNTER_STATUS_ENDED}
	wantFailure(t, "after a combat", func() { running.zoneFrom(over, "spell:spirit-guardians", "") }, "needs a combat")
}

// TestPlayConditionSourceNeedsAHeldCondition checks that a condition the combatant lacks fails the read, and that a
// condition held with no source answers absent.
func TestPlayConditionSourceNeedsAHeldCondition(t *testing.T) {
	t.Parallel()
	label := func(id string) string { return "who-" + id }
	c := &playv1.Combatant{
		Conditions:       []string{"condition:poisoned", "condition:prone"},
		ConditionSources: []*playv1.ConditionSource{{ConditionKey: "condition:prone", SourceLabel: "Goblin", EndsCombatantId: "x"}},
	}
	wantFailure(t, "a condition not held", func() { conditionSourceOf(c, "foe", "condition:blinded", label) }, "does not hold")
	if got := conditionSourceOf(c, "foe", "condition:poisoned", label); got["absent"] != true {
		t.Errorf("held with no source: %v, want absent", got)
	}
	if got := conditionSourceOf(c, "foe", "condition:prone", label); got["from"] != "Goblin" || got["of"] != "who-x" {
		t.Errorf("held with a source: %v, want from Goblin of who-x", got)
	}
}

// TestPlayCountFailsOnAnItemOrResourceOfTotalZero checks that charges and resource counts of total 0 fail as slots
// do, while the quantity of an item the character lacks answers 0.
func TestPlayCountFailsOnAnItemOrResourceOfTotalZero(t *testing.T) {
	t.Parallel()
	items := []*charactersv1.SheetMagicItem{{Key: "item:rope"}, {Key: "item:wand", ChargesMax: 7, ChargesLeft: 3}}
	vitals := &playv1.CharacterVitals{Resources: []*playv1.ResourceUsage{{Key: "r:none"}, {Key: "r:rage", Total: 3, Used: 1}}}
	wantFailure(t, "charges of an item with none", func() { chargesOf(items, "hero", "item:rope") }, "no charges")
	wantFailure(t, "a resource of total 0", func() { resourceCount(vitals, "hero", "r:none") }, "no resource")
	if left, total := chargesOf(items, "hero", "item:wand"); left != 3 || total != 7 {
		t.Errorf("wand: %d of %d, want 3 of 7", left, total)
	}
	if left, total := resourceCount(vitals, "hero", "r:rage"); left != 2 || total != 3 {
		t.Errorf("rage: %d of %d, want 2 of 3", left, total)
	}
	if n := quantityOf(items, "item:none"); n != 0 {
		t.Errorf("quantity of an absent item: %d, want 0", n)
	}
}
