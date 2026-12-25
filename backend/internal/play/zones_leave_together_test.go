package play

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Several creatures let go by one change (RN-37): each has its own line, read by who reads that creature's end (RN-10).

// leftText is what u reads of the lines that say an effect ended because its creature left.
func (c *cave) leftText(t *testing.T, u *user) string {
	t.Helper()
	var out strings.Builder
	for _, en := range c.logEntries(t, u, c.get(t, u)) {
		if en.GetEffect().GetReason() == "left_area" {
			out.WriteString(en.String() + "\n")
		}
	}
	return out.String()
}

// wantOwnLeftLines checks that each player reads the line of their own creature that left and nothing of the others.
func (c *cave) wantOwnLeftLines(t *testing.T, leave []string) {
	t.Helper()
	for label, u := range map[string]*user{"Toren": c.caio, "Brisa": c.bia} {
		got := c.leftText(t, u)
		if !slices.Contains(leave, label) {
			if got != "" {
				t.Errorf("%s's player reads %s, want no line of an end", label, got)
			}
			continue
		}
		for _, other := range leave { // their own label is in it, no other one
			if strings.Contains(got, other) != (other == label) {
				t.Errorf("%s's player reads of %s: %v, in %q", label, other, other != label, got)
			}
		}
	}
	for _, label := range leave {
		if !strings.Contains(c.leftText(t, c.master), label) {
			t.Errorf("the master reads no line of %s", label)
		}
	}
}

// Without a map the master takes two off the list at once: each player reads their own creature's line and nothing of the
// other's, and the undo holds both again.
func TestWebTellsEachOfTwoWhoLeaveAtOnceTheirOwnLine(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		leave  []string
		hidden bool // the master hides the second one after it was caught
	}{
		"a character and a monster":    {leave: []string{"Toren", "Goblin"}},
		"two characters":               {leave: []string{"Toren", "Brisa"}},
		"a character and a hidden one": {leave: []string{"Toren", "Goblin"}, hidden: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
				return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
			})
			c.passTo(t, c.theatreZoneFight(t), "Pensantus")
			c.castListed(t, c.ana, "Pensantus", webSpell, 2, tc.leave...)
			if tc.hidden {
				c.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, c.id(t, tc.leave[1]))
			}
			c.mustSetMembers(t, webSpell, c.members(t))
			c.wantOwnLeftLines(t, tc.leave)
			c.undoLast(t)
			for _, label := range tc.leave {
				c.wantWebbed(t, label, true)
			}
			if got := c.leftText(t, c.master); got != "" {
				t.Errorf("lines of the end after the undo = %s, want none", got)
			}
		})
	}
}

// A hidden caster's Web lets go of a character the master takes off the list: the player who reads it is told and reads
// the line, the others are not told, and an edit that frees nobody tells the master alone.
func TestWebTellsWhoReadsTheReleaseOfAQuietEdit(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:wizard", webSpell, false)
	c.castListed(t, c.master, conjurer, webSpell, 2, "Toren")
	w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		c.passTo(t, c.get(t, c.master), "Toren")
		w = c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	}
	if w != nil {
		if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
			t.Fatalf("RollEffectSave() error = %v", err)
		}
	}
	// What the web does to Toren is for his player alone.
	c.execSQL(t, `UPDATE combatant_states SET audience = 'owner' WHERE combatant_id = $1`, c.id(t, "Toren"))
	c.wantWebbed(t, "Toren", true)
	req := c.membersRequest(t, webSpell, c.members(t))
	edit := func(req *playv1.SetSpellZoneMembersRequest) func() {
		return func() {
			if _, err := setMembers(t, c.master, req); err != nil {
				t.Fatalf("SetSpellZoneMembers() error = %v", err)
			}
		}
	}
	wantHeard := func(what string, step func(), want string) {
		t.Helper()
		streams := c.listen(t)
		step()
		others := strings.NewReplacer("SpellCastsChanged,", "", "VitalsChanged,", "")
		if got := others.Replace(c.heard(t, streams)); got != want {
			t.Errorf("%s: heard %s, want %s", what, got, want)
		}
	}
	wantHeard("the release", edit(req), "master[EncounterChanged,CombatLogChanged] caio[EncounterChanged,CombatLogChanged] ana[] bia[]")
	c.wantWebbed(t, "Toren", false)
	if got := c.leftText(t, c.caio); !strings.Contains(got, "Toren") {
		t.Errorf("Toren's player reads %q, want the line of the end", got)
	}
	wantHeard("the same request again", edit(req), "master[EncounterChanged,CombatLogChanged] caio[] ana[] bia[]")
	wantHeard("an edit that frees nobody", edit(c.membersRequest(t, webSpell, c.members(t))), "master[EncounterChanged,CombatLogChanged] caio[] ana[] bia[]")
}

// The list edit lets go of a hidden creature: only the master's stream hears it (RN-10).
func TestWebLettingAHiddenCreatureGoTellsTheMasterAlone(t *testing.T) {
	t.Parallel()
	c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
	})
	c.passTo(t, c.theatreZoneFight(t), "Pensantus")
	c.castListed(t, c.ana, "Pensantus", webSpell, 2, "Goblin")
	c.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, c.id(t, "Goblin"))
	req := c.membersRequest(t, webSpell, c.members(t))
	streams := c.listen(t)
	if _, err := setMembers(t, c.master, req); err != nil {
		t.Fatalf("SetSpellZoneMembers() error = %v", err)
	}
	others := strings.NewReplacer("SpellCastsChanged,", "", "VitalsChanged,", "")
	if got, want := others.Replace(c.heard(t, streams)), "master[EncounterChanged,CombatLogChanged] caio[] ana[] bia[]"; got != want {
		t.Errorf("heard %s, want %s", got, want)
	}
	c.wantWebbed(t, "Goblin", false)
}
