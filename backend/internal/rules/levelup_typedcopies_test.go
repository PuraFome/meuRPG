package rules

import (
	"slices"
	"strings"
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

// typedCopyRow is one sheet with a typed copy and the level-up it asks for: want is the field the level-up is
// refused at ("" when it passes with the copy still there), and fixed is the sheet with the copy removed.
type typedCopyRow struct {
	name   string
	before Build
	ch     LevelUpChoices
	want   string
	fixed  func(b *Build)
}

// TestATypedCopyRefusesALevelUpOnlyWhereTheLevelChangesItsIssue: the level-up of a stored sheet is refused when a typed
// copy raises an issue the level changes and that still stands after it; it passes when the level brings the sheet
// within its number, with the copy still there, and it passes once the copy is removed.
func TestATypedCopyRefusesALevelUpOnlyWhereTheLevelChangesItsIssue(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	cc, cw, cw2 := spellsAt(c, "class:cleric", 0), spellsAt(c, "class:cleric", 1), spellsAt(c, "class:cleric", 2)
	l0, l1, l2 := spellsAt(c, "class:warlock", 0), spellsAt(c, "class:warlock", 1), spellsAt(c, "class:warlock", 2)
	typed := func(k string) bool {
		return k == "spell:darkness" || k == "spell:hellish-rebuke" || k == "spell:thaumaturgy"
	}
	l0, l1, l2 = slices.DeleteFunc(l0, typed), slices.DeleteFunc(l1, typed), slices.DeleteFunc(l2, typed)
	cc, cw, cw2 = slices.DeleteFunc(cc, typed), slices.DeleteFunc(cw, typed), slices.DeleteFunc(cw2, typed)
	hp := LevelUpHitPoints{Average: true}
	clericOwn := cat(take(cw, 0, 4), take(cw2, 0, 3))
	rows := []typedCopyRow{
		{
			// a. A prepared caster: its number grows with the level and a level-up removes no prepared spell.
			name: "cleric 5 -> 6, one prepared over",
			before: spellBuild{
				race: "race:tiefling", classes: one("class:cleric", "", 5), cantrips: cat(take(cc, 0, 3), []string{"spell:thaumaturgy"}),
				prepared: cat(clericOwn, []string{"spell:hellish-rebuke"}),
			}.build(),
			ch: LevelUpChoices{Class: "class:cleric", HitPoints: hp},
		},
		{
			// b. A cantrip count: the level adds exactly its new cantrips, so 4 over 3 is a new issue.
			name: "warlock 3 -> 4, a typed cantrip",
			before: spellBuild{
				race: "race:tiefling", classes: one("class:warlock", "subclass:fiend", 3), cantrips: cat(take(l0, 0, 2), []string{"spell:thaumaturgy"}),
				known: cat(take(l1, 0, 2), take(l2, 0, 2)),
				picks: []string{"feature:pact-of-the-chain", "feature:eldritch-invocation-armor-of-shadows", "feature:eldritch-invocation-devils-sight"},
			}.build(),
			ch:   LevelUpChoices{Class: "class:warlock", Cantrips: []string{l0[2]}, Spells: []string{l2[2]}, AbilityIncrease: map[Ability]int{CHA: 2}, HitPoints: hp},
			want: "full.cantrip_keys",
			fixed: func(b *Build) {
				b.Cantrips = take(l0, 0, 2)
			},
		},
		{
			// c. A spell above the highest spell level the sheet casts: a paladin 1 casts none.
			name: "paladin 1 -> 2, a typed 2nd-level spell",
			before: spellBuild{
				race: "race:tiefling", classes: one("class:paladin", "", 1), prepared: []string{"spell:darkness"},
			}.build(),
			ch:   LevelUpChoices{Class: "class:paladin", FeatureChoices: []string{"feature:fighting-style-defense"}, HitPoints: hp},
			want: "full.prepared_spell_keys[0]",
			fixed: func(b *Build) {
				b.SpellsPrepared = nil
			},
		},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			err := CheckLevelUp(r.before, mustApply(t, c, r.before, r.ch), c)
			if r.want == "" {
				if err != nil {
					t.Errorf("CheckLevelUp() with the copy = %v, want nil", err)
				}
				return
			}
			wantRefusal(t, err, LevelUpReasonSheetIssue, r.want)
			r.fixed(&r.before)
			if err := CheckLevelUp(r.before, mustApply(t, c, r.before, r.ch), c); err != nil {
				t.Errorf("CheckLevelUp() with the copy removed = %v, want nil", err)
			}
		})
	}
}

// TestAPickOfAGrantedSpellExemptsItsTypedCopy: a tiefling warlock with the Pact of the Tome who picked Thaumaturgy as a
// Tome cantrip is given it by the pick (collectPicks), so a typed copy of it is exempt from the class's list; the same
// sheet without the pick gets the off-list issue.
func TestAPickOfAGrantedSpellExemptsItsTypedCopy(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	l0 := slices.DeleteFunc(spellsAt(c, "class:warlock", 0), func(k string) bool { return k == "spell:thaumaturgy" })
	tome := "feature:pact-of-the-tome#cantrips"
	build := func(picks ...string) Build {
		return spellBuild{
			race: "race:tiefling", classes: one("class:warlock", "", 3), cantrips: cat(take(l0, 0, 2), []string{"spell:thaumaturgy"}),
			picks: append([]string{"feature:pact-of-the-tome"}, picks...),
		}.build()
	}
	offList := func(b Build) bool {
		return slices.ContainsFunc(issuesAt(Derive(b, c), "full.cantrip_keys[2]"), func(s string) bool { return strings.HasPrefix(s, IssueSpellNotOnList+": ") })
	}
	if offList(build(ScopedChoice(tome, "spell:thaumaturgy"))) {
		t.Errorf("a typed Thaumaturgy picked as a Tome cantrip raised %v, want no off-list issue", issuesAt(Derive(build(ScopedChoice(tome, "spell:thaumaturgy")), c), "full.cantrip_keys[2]"))
	}
	if !offList(build()) {
		t.Errorf("a typed Thaumaturgy without the pick raised %v, want the off-list issue", issuesAt(Derive(build(), c), "full.cantrip_keys[2]"))
	}
}
