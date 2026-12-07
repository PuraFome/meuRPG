package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Uncanny Dodge as the Hunter's pick (#1302). SRD 5.1, Ranger (Hunter), Superior Hunter's Defense (level 15),
// Uncanny Dodge: when an attacker the ranger can see hits it with an attack, the ranger can use its reaction
// to halve the attack's damage against it. The fixture is reactorFight (combat_reaction_each_test.go): the
// Goblin (+4 to hit, a sword of 1d6+2) next to the ranger Reator, who is human with Dexterity 14 (+1 of the
// human): 15, modifier +2, armor class 12. A d20 of 15 makes 19, a hit; a typed damage of 6 makes 8. These
// tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	superiorUncannyDodge = "feature:superior-hunters-defense-uncanny-dodge"
	superiorEvasion      = "feature:superior-hunters-defense-evasion"
)

// hunterRanger is the Reator of reactorFight as a Hunter ranger of the level with the pick of Superior Hunter's Defense.
func hunterRanger(level int32, pick string) func(t *testing.T, a *armed) *charactersv1.Character {
	return func(t *testing.T, a *armed) *charactersv1.Character {
		t.Helper()
		return a.ana.heroWith(t, a.campaignID, "Reator", classLevel("class:ranger", level, "subclass:hunter"), abilities(10, 14, 12, 14, 8), nil, nil, []string{pick})
	}
}

// hunterLoweredTo14 is a Hunter ranger made at the 15th level with the pick, whose class level the master then lowers
// to 14: the player's own creation of a pick that is not offered is refused, the master's edit of a sheet is not
// (choices.go, refuseChoices), and at 14 Superior Hunter's Defense is not on the sheet.
func hunterLoweredTo14(t *testing.T, a *armed) *charactersv1.Character {
	t.Helper()
	made := hunterRanger(15, superiorUncannyDodge)(t, a)
	sheet := made.GetSheet()
	sheet.GetFull().Classes[0].Level = 14
	res, err := a.master.characters.UpdateCharacter(t.Context(), connect.NewRequest(&charactersv1.UpdateCharacterRequest{
		CampaignId: a.campaignID, CharacterId: made.GetId(), Revision: made.GetRevision(), Name: "Reator", Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("UpdateCharacter(Reator lowered to level 14) error = %v", err)
	}
	return res.Msg.GetCharacter()
}

// rogueHunter is the Reator as a rogue of the 5th level (Uncanny Dodge) and a Hunter ranger of the 15th with the pick.
func rogueHunter(t *testing.T, a *armed) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 14, 8), RaceKey: "race:human",
		Classes:           []*charactersv1.ClassLevel{classLevel("class:rogue", 5, ""), classLevel("class:ranger", 15, "subclass:hunter")},
		FeatureChoiceKeys: []string{superiorUncannyDodge},
	}}}
	res, err := a.ana.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Reator", Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Reator) error = %v", err)
	}
	return res.Msg.GetCharacter()
}

// goblinHitsReator has the Goblin hit the ranger and the master roll the damage: it returns the pending damage's ID.
func goblinHitsReator(t *testing.T, a *armed, e *playv1.Encounter) string {
	t.Helper()
	return goblinHitsReatorWith(t, a, e, d20(15))
}

// goblinHitsReatorWith is goblinHitsReator with the attack's roll.
func goblinHitsReatorWith(t *testing.T, a *armed, e *playv1.Encounter, roll func(*playv1.RollAttackRequest)) string {
	t.Helper()
	hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Reator", roll)
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	return hit.GetPendingDamage().GetId()
}

// uncannyWindows are the Uncanny Dodge windows the ranger's player reads.
func (a *armed) uncannyWindows(t *testing.T) []*playv1.ReactionWindow {
	t.Helper()
	var out []*playv1.ReactionWindow
	for _, w := range a.windows(t, a.ana) {
		if w.GetKind() == playv1.ReactionKind_REACTION_KIND_UNCANNY_DODGE {
			out = append(out, w)
		}
	}
	return out
}

// The Hunter who picked Uncanny Dodge is asked when the Goblin it sees hits it: the window shows the 8 and
// the 4 it would be halved to, "Usar" lands 4 (8 / 2), spends the reaction and tells the log.
func TestUncannyDodgeIsOfferedToAHunterWhoPickedIt(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, hunterRanger(15, superiorUncannyDodge))
	pending := goblinHitsReator(t, a, e)
	ws := a.uncannyWindows(t)
	if len(ws) != 1 || ws[0].GetUncannyDodge().GetDamage() != 8 || ws[0].GetUncannyDodge().GetHalved() != 4 {
		t.Fatalf("the ranger's windows = %v, want one Uncanny Dodge with 8 halved to 4", ws)
	}
	res := a.mustAnswer(t, a.ana, e, ws[0].GetId(), useAnswer(0))
	if r := res.GetResult().GetUncannyDodge(); r.GetDamageBefore() != 8 || r.GetDamageAfter() != 4 {
		t.Errorf("the result = %v, want 8 -> 4", r)
	}
	if !byLabel(t, res.GetEncounter(), "Reator").GetReactionUsed() {
		t.Error("the ranger's reaction is not used")
	}
	if status, amount := a.pendingOf(t, pending); status != "rolled" || amount != 4 {
		t.Errorf("the pending damage = %s for %d, want rolled for 4", status, amount)
	}
	if !a.logSays(t, a.master, e, "usou Esquiva Sobrenatural") {
		t.Error("the master's log has no Esquiva Sobrenatural line")
	}
}

// CONTRAST: no window where the rule gives none. A ranger that picked Evasion has no reaction to the hit; a
// ranger of the 14th level has no Superior Hunter's Defense yet, whatever it wrote down; and a Goblin the ranger
// cannot see (invisible) is not an attacker "the ranger can see". The damage lands in full: 8.
func TestUncannyDodgeIsNotOfferedWhereTheRuleGivesNone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		build     func(t *testing.T, a *armed) *charactersv1.Character
		invisible bool
	}{
		{"the pick is Evasion", hunterRanger(15, superiorEvasion), false},
		{"the ranger is of the 14th level", hunterLoweredTo14, false},
		{"the Goblin is unseen", hunterRanger(15, superiorUncannyDodge), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := reactorFight(t, tc.build)
			if tc.invisible {
				a.setConditions(t, e, "Goblin", "condition:invisible")
			}
			roll := d20(15)
			if tc.invisible { // an unseen attacker attacks with advantage: two d20, the higher counts (15 + 4 = 19)
				roll = func(r *playv1.RollAttackRequest) { r.D20Faces = []int32{15, 2} }
			}
			pending := goblinHitsReatorWith(t, a, e, roll)
			if ws := a.uncannyWindows(t); len(ws) != 0 {
				t.Errorf("the ranger's windows = %v, want none", ws)
			}
			if status, amount := a.pendingOf(t, pending); amount != 8 {
				t.Errorf("the pending damage = %s for %d, want 8 in full", status, amount)
			}
		})
	}
}

// CONTRAST: a rogue of the 5th level who is also a Hunter of the 15th with the pick has Uncanny Dodge twice on
// the sheet and one reaction: exactly one window, and the halving is made once (8 / 2 = 4, not 2).
func TestARogueAndHunterGetsExactlyOneUncannyDodgeWindow(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, rogueHunter)
	pending := goblinHitsReator(t, a, e)
	ws := a.uncannyWindows(t)
	if len(ws) != 1 {
		t.Fatalf("the ranger's windows = %v, want exactly one", ws)
	}
	a.mustAnswer(t, a.ana, e, ws[0].GetId(), useAnswer(0))
	if n := len(a.uncannyWindows(t)); n != 0 {
		t.Errorf("windows left after the answer: %d, want none", n)
	}
	if status, amount := a.pendingOf(t, pending); status != "rolled" || amount != 4 {
		t.Errorf("the pending damage = %s for %d, want rolled for 4", status, amount)
	}
}
