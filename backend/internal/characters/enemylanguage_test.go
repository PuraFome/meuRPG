package characters

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

const (
	enemyType    = "feature:favored-enemy-1-type"
	rangerGround = "feature:natural-explorer-1-terrain-type"
)

// enemyRanger is a human acolyte ranger 1 with a giant favored enemy and these picks beside it.
func enemyRanger(picks ...string) *charactersv1.CharacterSheet {
	sheet := choiceSheet("race:human", "", "class:ranger", "", 1, append([]string{
		rules.ScopedChoice(enemyType, "creature-type:giant"),
		rules.ScopedChoice(rangerGround, "terrain:forest"),
	}, picks...)...)
	sheet.GetFull().Languages = nil
	return sheet
}

// A save refuses a new free pick of the enemy's language as it refuses one of Common, which the race gives, and keeps
// the pick the stored sheet held.
func TestASaveRefusesANewFreePickOfTheEnemysLanguageAsItDoesCommon(t *testing.T) {
	t.Parallel()
	tb := newChoiceTable(t)
	enemy := rules.ScopedChoice(rules.LanguagePickKey(enemyType), "language:giant")
	human := rules.LanguagePickKey("race:human")
	c, err := tb.create(tb.ana, enemyRanger(enemy))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, language := range []string{"language:common", "language:giant"} {
		_, err := tb.ana.update(t, c, c.GetName(), enemyRanger(enemy, rules.ScopedChoice(human, language)))
		r := choiceRefusal(t, "saving a new pick of "+language, err)
		if r.GetReason() != charactersv1.ChoiceRefusalReason_CHOICE_REFUSAL_REASON_PREREQUISITE_UNMET || !slices.Contains(issueKeys(r), human+"|"+language) {
			t.Errorf("%s: refusal = %v, want PREREQUISITE_UNMET on %s", language, r, human)
		}
	}
	_, err = tb.create(tb.ana, enemyRanger(enemy, rules.ScopedChoice(human, "language:giant")))
	choiceRefusal(t, "creating with both at once", err)

	// The race's pick held, the enemy's Giant chosen later, and both saved again.
	complete := enemyRanger(rules.ScopedChoice(human, "language:giant"), rules.ScopedChoice(rules.LanguagePickKey(enemyType), rules.LanguageNone))
	held := tb.openChoice(t, tb.caio, complete, enemyRanger(rules.ScopedChoice(human, "language:giant")))
	both := enemyRanger(rules.ScopedChoice(human, "language:giant"), enemy)
	for range 2 {
		if held, err = tb.caio.update(t, held, held.GetName(), both); err != nil {
			t.Fatalf("save beside the pick already held: %v", err)
		}
	}
}

// Completing the choices of a locked sheet cannot take the enemy's language twice in one request either.
func TestCompletingChoicesRefusesTheEnemysLanguageTwice(t *testing.T) {
	t.Parallel()
	tb := newChoiceTable(t)
	c := tb.openChoice(t, tb.ana, enemyRanger(rules.ScopedChoice(rules.LanguagePickKey(enemyType), rules.LanguageNone)), enemyRanger())
	tb.h.lockSheets(tb.campaign)
	c = tb.ana.get(t, tb.campaign, c.GetId())
	_, err := tb.complete(tb.ana, c,
		pick(rules.LanguagePickKey(enemyType), "language:giant"),
		pick(rules.LanguagePickKey("race:human"), "language:giant"))
	r := choiceRefusal(t, "completing with Giant twice", err)
	if r.GetReason() != charactersv1.ChoiceRefusalReason_CHOICE_REFUSAL_REASON_PREREQUISITE_UNMET {
		t.Errorf("refusal = %v, want PREREQUISITE_UNMET", r)
	}
}
