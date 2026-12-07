package rules

import (
	"slices"
	"testing"
)

// TestLevelUpRefusedWhileTypedCopiesPutTheClassOverItsNumber: a tiefling warlock 5 who typed Hellish Rebuke and
// Darkness beside six known spells is over its number of spells known, and the level-up to 6 changes the number the
// issue names, so checkNewIssues sees a new issue; it levels up once the two copies are removed. Its typed Thaumaturgy
// raises the same off-list issue before and after, so it refuses nothing.
func TestLevelUpRefusedWhileTypedCopiesPutTheClassOverItsNumber(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	l0, l1, l2, l3 := spellsAt(c, "class:warlock", 0), spellsAt(c, "class:warlock", 1), spellsAt(c, "class:warlock", 2), spellsAt(c, "class:warlock", 3)
	typed := func(k string) bool { return k == "spell:darkness" || k == "spell:hellish-rebuke" }
	l1, l2, l3 = slices.DeleteFunc(l1, typed), slices.DeleteFunc(l2, typed), slices.DeleteFunc(l3, typed)
	own := cat(take(l1, 0, 2), take(l2, 0, 2), take(l3, 0, 2))
	before := spellBuild{
		race: "race:tiefling", classes: one("class:warlock", "subclass:fiend", 5), cantrips: cat(take(l0, 0, 2), []string{"spell:thaumaturgy"}),
		known: cat(own, []string{"spell:hellish-rebuke", "spell:darkness"}),
		picks: []string{"feature:pact-of-the-chain", "feature:eldritch-invocation-armor-of-shadows", "feature:eldritch-invocation-devils-sight", "feature:eldritch-invocation-beast-speech"},
	}.build()
	ch := LevelUpChoices{Class: "class:warlock", Spells: []string{l3[2]}, HitPoints: LevelUpHitPoints{Average: true}}

	wantRefusal(t, CheckLevelUp(before, mustApply(t, c, before, ch), c), LevelUpReasonSheetIssue, "full.known_spell_keys")

	before.SpellsKnown = own
	if err := CheckLevelUp(before, mustApply(t, c, before, ch), c); err != nil {
		t.Errorf("CheckLevelUp() after removing the typed copies = %v, want nil", err)
	}
}
