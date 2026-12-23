package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The release of a held cantrip made with a weapon is the weapon's attack with the spell's part, made with the
// reaction, from the square and with the reach it has then; and what another player reads of the attack.

// heldDagger is cantripFight with Toren holding the cantrip made with the dagger for the goblin, on the goblin's turn.
func heldDagger(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := cantripFight(t)
	a.mustReady(t, a.caio, a.readySpell(t, e, "Toren", emberKey+"@equipment:dagger", 0, "Goblin"))
	return a, a.passTo(t, e, "Goblin")
}

// The release rolls the weapon's attack with the spell's part, spends the reaction and ends the concentration; one
// undo takes it all back, and the energy is held again.
func TestAHeldWeaponCantripIsReleasedWithTheWeaponAndItsSpell(t *testing.T) {
	t.Parallel()
	a, e := heldDagger(t)
	w := a.mustFire(t, e, "Toren")
	a.h.roller.queue(15)
	if res := a.mustAnswer(t, a.caio, e, w.GetId(), useSpellAnswer); !res.GetResult().GetUsed() {
		t.Fatalf("the release = %v", res.GetResult())
	}
	pending := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()
	if len(pending) != 1 {
		t.Fatalf("pending damages = %v, want the hit's", pending)
	}
	wantParts(t, pending[0], daggerPart(1, false), emberPart(1, false))
	toren := byLabel(t, a.get(t, a.caio), "Toren")
	if !toren.GetReactionUsed() || toren.GetConcentrationSpell() != "" || a.readiedStatus(t, "Toren") != readiedFired {
		t.Errorf("after the release: reaction %v, concentration %q, row %q", toren.GetReactionUsed(), toren.GetConcentrationSpell(), a.readiedStatus(t, "Toren"))
	}

	a.mustUndo(t, e)
	toren = byLabel(t, a.get(t, a.caio), "Toren")
	if toren.GetReactionUsed() || toren.GetConcentrationSpell() != emberKey || a.readiedStatus(t, "Toren") != readiedWaiting || !a.readiedOpen(t, "Toren") {
		t.Errorf("after the undo: reaction %v, concentration %q, row %q", toren.GetReactionUsed(), toren.GetConcentrationSpell(), a.readiedStatus(t, "Toren"))
	}
	if got := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages(); len(got) != 0 {
		t.Errorf("after the undo: pending damages = %v", got)
	}
}

// The reach is the line's at the release: a target that stepped away is out of reach, and the window stays.
func TestAHeldWeaponCantripIsReleasedWithTheReachItHasThen(t *testing.T) {
	t.Parallel()
	a, e := heldDagger(t)
	w := a.mustFire(t, e, "Toren")
	a.moveTo(t, e, "Goblin", 6, 3)
	_, err := a.answerReaction(t, a.caio, e, w.GetId(), useSpellAnswer)
	wantBlockedBy(t, "the release out of reach", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH)
	if !a.readiedOpen(t, "Toren") {
		t.Error("the refused release closed the window")
	}
}

// Concentration lost before the release: the held cantrip is gone, and there is nothing to release.
func TestAHeldWeaponCantripIsLostWithTheConcentration(t *testing.T) {
	t.Parallel()
	a, e := heldDagger(t)
	window := a.mustFire(t, e, "Toren")
	hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", d20(19))
	a.h.roller.queue(1)
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), inAppDamage)
	if _, err := a.settle(t, a.master, e, hit.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	w := a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if _, err := a.resolveConcentration(t, a.caio, e, w.GetId(), concentrationFace(1)); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	if a.readiedStatus(t, "Toren") == readiedWaiting || a.readiedOpen(t, "Toren") {
		t.Errorf("after the lost concentration: row %q, window open %v", a.readiedStatus(t, "Toren"), a.readiedOpen(t, "Toren"))
	}
	_, err := a.answerReaction(t, a.caio, e, window.GetId(), useSpellAnswer)
	if code := connect.CodeOf(err); code != connect.CodeFailedPrecondition && code != connect.CodeNotFound && code != connect.CodeAborted {
		t.Errorf("the release after it error = %v, want it refused", err)
	}
}

// One undo takes back the attack, the action and the damage it opened; the damage's roll is undone as any other.
func TestUndoKindAttackRolledWeaponCantrip(t *testing.T) {
	t.Parallel()
	a, e := cantripFight(t)
	w := newUndoWatch(t, a)
	var pending string
	w.run(t, "the cantrip's attack", nil, func() {
		a.mustAttack(t, a.caio, e, "Toren", emberKey+"@equipment:dagger", "Goblin", d20(15))
	})
	pending = a.mustAttack(t, a.caio, e, "Toren", emberKey+"@equipment:dagger", "Goblin", d20(15)).GetPendingDamage().GetId()
	w.run(t, "the cantrip's damage", nil, func() {
		a.h.roller.queue(3, 5)
		a.mustDamage(t, a.caio, e, pending, inAppDamage)
	})
}

// The attack's line names the cantrip and the weapon to everyone who may read it; the dice and the parts are the
// attacker's player's and the master's, another player reads what a plain dagger attack gives them.
func TestTheLogOfAWeaponCantripForEachReader(t *testing.T) {
	t.Parallel()
	a, e := cantripFight(t)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberKey+"@equipment:dagger", "Goblin", d20(15))
	a.h.roller.queue(3, 5)
	a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), inAppDamage)
	for name, u := range map[string]*user{"the master": a.master, "the owner": a.caio, "another player": a.ana} {
		lines := a.readiedLines(t, u, e, playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK)
		if len(lines) != 1 {
			t.Fatalf("%s reads %d attack lines, want one", name, len(lines))
		}
		l := lines[0]
		if l.GetKeyNamePt() != "Lâmina de Brasa com Adaga" || l.GetKey() != emberKey+"@equipment:dagger" {
			t.Errorf("%s reads %q (%q), want the cantrip and the weapon", name, l.GetKeyNamePt(), l.GetKey())
		}
		whole := u != a.ana
		if got := len(l.GetDamage().GetParts()); (whole && got != 2) || (!whole && got != 0) {
			t.Errorf("%s reads %d parts of the damage", name, got)
		}
		if whole == (l.GetAttackRoll() == nil) {
			t.Errorf("%s reads the attack roll %v", name, l.GetAttackRoll())
		}
	}
	// The name of a table spell is not told on the table screen (RN-23).
	mustNotContain(t, "the table screen", asJSON(t, a.mustGetScreen(t)), "Brasa", emberKey)
}

// A player who is asked to react to an attacker they do not see reads the weapon, as of a plain attack: nothing
// says a cantrip was cast.
func TestAnUnseenAttackersCantripIsToldAsTheWeaponInAReactionPrompt(t *testing.T) {
	t.Parallel()
	a := weaponCantripParty(t, plainWizard(5))
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_STORY, Name: "Vulto",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
			WeaponKeys: []string{"equipment:dagger"}, CantripKeys: []string{emberKey},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter() error = %v", err)
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: res.Msg.GetCharacter().GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 20, "Brisa": 1},
		reveal:   []string{"Vulto"},
		at:       map[string][2]int32{"Vulto": {3, 3}, "Pensantus": {4, 3}, "Toren": {10, 3}, "Brisa": {8, 8}},
	})
	a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", fireBolt, 0, ""))
	e = a.passTo(t, e, "Vulto")
	hideAgain(t, a, e, "Vulto")
	hit := a.mustAttack(t, a.master, e, "Vulto", emberKey+"@equipment:dagger", "Pensantus", d20(19))
	a.h.roller.queue(1, 1)
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), inAppDamage)
	if _, err := a.settle(t, a.master, e, hit.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if got := w.GetTrigger(); got.GetActionKey() != "equipment:dagger" || got.GetActionNamePt() != "Adaga" {
		t.Errorf("Ana reads the trigger %q (%q), want the dagger", got.GetActionKey(), got.GetActionNamePt())
	}
	w = a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if got := w.GetTrigger().GetActionKey(); got != emberKey+"@equipment:dagger" {
		t.Errorf("the master reads the trigger %q, want the cantrip's line", got)
	}
}
