package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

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
	e = a.passTo(t, e, "Goblin")
	return a, e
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
	wantDamageParts(t, pending[0], daggerPart(1, false), emberPart(1, false))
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
	// With the release's window open nothing may attack him: he gives the concentration up himself.
	if _, err := a.caio.combat.EndConcentration(t.Context(), connect.NewRequest(&playv1.EndConcentrationRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Toren"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("EndConcentration() error = %v", err)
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

// The attack's line names the cantrip and the weapon to everyone who may read it. Field by field, every reader gets
// what a plain dagger attack gives them, but for the key, the name, and the spell's dice and part.
func TestTheLogOfAWeaponCantripForEachReader(t *testing.T) {
	t.Parallel()
	cantrip := daggerLines(t, emberKey+"@equipment:dagger", []int{3, 5})
	plain := daggerLines(t, "equipment:dagger", []int{3})
	for name, l := range cantrip.lines {
		wantCantripName(t, name, l)
		want := plain.lines[name]
		if got := l.GetDamage().GetAmount() - want.GetDamage().GetAmount(); got != 5 {
			t.Errorf("%s reads %d more damage than the dagger, want the spell's 5", name, got)
		}
		whole := name != "another player"
		// The dagger alone has no parts; the cantrip's has the weapon's and the spell's.
		if got := len(l.GetDamage().GetParts()) - len(want.GetDamage().GetParts()); (whole && got != 2) || (!whole && got != 0) {
			t.Errorf("%s reads %d more parts than of the dagger", name, got)
		}
		if (l.HitPointsAfter == nil) != (want.HitPointsAfter == nil) || (name == "the master" && want.GetHitPointsAfter()-l.GetHitPointsAfter() != 5) {
			t.Errorf("%s reads %d hit points after, the dagger %d: want the spell's 5 less for the master", name, l.GetHitPointsAfter(), want.GetHitPointsAfter())
		}
		if a, b := comparableLine(l, whole), comparableLine(want, whole); !proto.Equal(a, b) {
			t.Errorf("%s reads %v, want as the dagger %v", name, a, b)
		}
	}
	mustNotContain(t, "the table screen", cantrip.screen, "Brasa", emberKey) // RN-23
}

// wantCantripName wants the line to name the cantrip and the weapon.
func wantCantripName(t *testing.T, reader string, l *playv1.CombatLogEntry) {
	t.Helper()
	if l.GetKeyNamePt() != "Lâmina de Brasa com Adaga" || l.GetKey() != emberKey+"@equipment:dagger" {
		t.Errorf("%s reads %q (%q), want the cantrip and the weapon", reader, l.GetKeyNamePt(), l.GetKey())
	}
}

// comparableLine is a line without what differs between two fights and between a cantrip and its weapon. The roll and the
// parts stay for a reader who must not have them, so that anything of the spell inside them fails the comparison.
func comparableLine(l *playv1.CombatLogEntry, whole bool) *playv1.CombatLogEntry {
	c := proto.Clone(l).(*playv1.CombatLogEntry)
	c.Id, c.ActorId, c.TargetId, c.At, c.Seq, c.Key, c.KeyNamePt = "", "", "", nil, 0, "", ""
	c.HitPointsAfter = nil
	if d := c.Damage; d != nil {
		d.Amount = 0
		if whole {
			d.Roll, d.Parts = nil, nil
		}
	}
	return c
}

type readLines struct {
	lines  map[string]*playv1.CombatLogEntry
	screen string
}

// daggerLines is what each reader gets of Toren's attack with the line of the key and its damage.
func daggerLines(t *testing.T, key string, faces []int) readLines {
	t.Helper()
	// The goblin survives both damages: a defeat would tell the two lines apart by itself.
	a, e := cantripFightAgainst(t, &rulesv1.TableSpellWeaponAttack{Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"}}, 30)
	hit := a.mustAttack(t, a.caio, e, "Toren", key, "Goblin", d20(15))
	a.h.roller.queue(faces...)
	a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), inAppDamage)
	out := readLines{lines: map[string]*playv1.CombatLogEntry{}, screen: asJSON(t, a.mustGetScreen(t))}
	for name, u := range map[string]*user{"the master": a.master, "the owner": a.caio, "another player": a.ana} {
		lines := a.readiedLines(t, u, e, playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK)
		if len(lines) != 1 {
			t.Fatalf("%s reads %d attack lines, want one", name, len(lines))
		}
		out.lines[name] = lines[0]
	}
	return out
}

// A release with the weapon no longer in hand is refused and leaves the window open.
func TestAHeldWeaponCantripIsNotReleasedWithTheWeaponStowed(t *testing.T) {
	t.Parallel()
	a, e := heldDagger(t)
	w := a.mustFire(t, e, "Toren")
	a.mustSwap(t, a.master, a.toren, "equipment:dagger", false)
	if _, err := a.answerReaction(t, a.caio, e, w.GetId(), useSpellAnswer); err == nil {
		t.Error("the release with the dagger stowed was not refused")
	}
	if !a.readiedOpen(t, "Toren") {
		t.Error("the refused release closed the window")
	}
}

// A release at a target that was defeated is refused.
func TestAHeldWeaponCantripIsNotReleasedAtADefeatedTarget(t *testing.T) {
	t.Parallel()
	a, e := heldDagger(t)
	w := a.mustFire(t, e, "Toren")
	if _, err := a.adjustHP(t, e, "Goblin", func(r *playv1.AdjustCombatantHitPointsRequest) {
		r.Change = &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 100}
	}); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if _, err := a.answerReaction(t, a.caio, e, w.GetId(), useSpellAnswer); err == nil {
		t.Error("the release at a defeated target was not refused")
	}
}

// A player who is asked to react to an attacker they do not see gets no trigger and no source, as with a plain
// dagger; the master gets the row.
func TestAnUnseenAttackersCantripIsNotToldInAReactionPrompt(t *testing.T) {
	t.Parallel()
	a := weaponCantripParty(t, plainWizard(5))
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Vulto",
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
	if w.GetTrigger() != nil || w.GetConcentrationSave().GetSourceLabel() != "" {
		t.Errorf("Ana reads the trigger %v and the source %q, want neither", w.GetTrigger(), w.GetConcentrationSave().GetSourceLabel())
	}
	w = a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if got := w.GetTrigger().GetActionKey(); got != emberKey+"@equipment:dagger" {
		t.Errorf("the master reads the trigger %q, want the cantrip's line", got)
	}
}
