package play

import (
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A table cantrip that is a weapon attack, in a fight: what the turn offers. The name is invented.

const emberKey = "spell:lamina-de-brasa@mesa"

// cantripFight is a fight where Toren is a fighter 5 (Extra Attack) and wizard 1 with the cantrip, a longsword
// and a dagger, next to a goblin.
func cantripFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	return cantripFightWith(t, &rulesv1.TableSpellWeaponAttack{Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"}})
}

// cantripFightWith is cantripFight with the cantrip's additions given.
func cantripFightWith(t *testing.T, adds *rulesv1.TableSpellWeaponAttack) (*armed, *playv1.Encounter) {
	t.Helper()
	return cantripFightAgainst(t, adds, 0)
}

// cantripFightAgainst is cantripFightWith with a goblin of the hit points given; 0 keeps the party's (7).
func cantripFightAgainst(t *testing.T, adds *rulesv1.TableSpellWeaponAttack, goblinHP int32) (*armed, *playv1.Encounter) {
	t.Helper()
	return cantripFightRolling(t, adds, goblinHP, 3)
}

// cantripFightRolling is cantripFightAgainst with the goblin's initiative roll.
func cantripFightRolling(t *testing.T, adds *rulesv1.TableSpellWeaponAttack, goblinHP int32, goblinRoll int) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.createEmber(t, adds)
		a.toren = a.emberHero(t, a.caio, "Toren", 5)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{rapier}, nil)
	})
	if goblinHP > 0 { // after newArmedWith, which makes the party's goblin once the heroes are made
		a.goblin = a.master.npc(t, a.campaignID, "Goblin", goblinHP, 12)
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{goblinRoll},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	return a, e
}

// createEmber makes the table's cantrip.
func (a *armed) createEmber(t *testing.T, adds *rulesv1.TableSpellWeaponAttack) {
	t.Helper()
	spell := tableSpell("Lâmina de Brasa", 0, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH, tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
	spell.WeaponAttack = adds
	if _, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
		CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: spell},
	})); err != nil {
		t.Fatalf("CreateTableEntry() error = %v", err)
	}
}

// emberHero is a fighter of the level and wizard 1 with the cantrip, a longsword and a dagger.
func (a *armed) emberHero(t *testing.T, u *user, name string, fighter int32) *charactersv1.Character {
	t.Helper()
	res, err := u.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: name,
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 16, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:human",
			Classes:    []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: fighter}, {ClassKey: "class:wizard", Level: 1}},
			WeaponKeys: []string{longsword, "equipment:dagger"}, CantripKeys: []string{emberKey},
			FeatureChoiceKeys: []string{"feature:fighter-fighting-style-defense"},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter() error = %v", err)
	}
	return res.Msg.GetCharacter()
}

// The cantrip made with a weapon is offered while the action is free, and not once a weapon attack of the Attack
// action took it, with a second attack left and two light weapons or not: it is never a bonus action attack.
func TestAWeaponAttackCantripTakesTheWholeActionInTheTurnOptions(t *testing.T) {
	t.Parallel()
	a, e := cantripFight(t)
	row := emberKey + "@equipment:dagger"
	before := a.mustOptions(t, a.caio, e, "Toren")
	if o := attackOption(before, row); !o.GetEnabled() || o.GetAttack().GetCastSpellKey() != emberKey || o.GetAttack().GetWeaponKey() != "equipment:dagger" {
		t.Fatalf("before the attack: %v, want the cantrip row enabled", o)
	}
	if targetOf(before, row, "Goblin") == nil {
		t.Errorf("targets of %s = %v, want the goblin next to Toren", row, before.GetAttackTargets())
	}
	a.mustAttack(t, a.caio, e, "Toren", longsword, "Goblin", d20(2))
	after := a.mustOptions(t, a.caio, e, "Toren")
	if o := attackOption(after, longsword); !o.GetEnabled() {
		t.Errorf("the second attack of Extra Attack = %v, want enabled", o)
	}
	o := attackOption(after, row)
	if o.GetEnabled() || o.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ACTION_USED || o.GetBonusRule() != rulesv1.BonusAttackRule_BONUS_ATTACK_RULE_UNSPECIFIED {
		t.Errorf("after the attack: %v, want the cantrip row disabled by the used action", o)
	}
}

// Ready takes the line as it takes an attack cantrip: held as a spell, with concentration, never as a weapon
// attack. Its release is refused until the combat side rolls it.
func TestAWeaponAttackCantripIsReadiedAsASpell(t *testing.T) {
	t.Parallel()
	a, e := cantripFight(t)
	row := emberKey + "@equipment:dagger"
	ready := func(kind playv1.ReadiedKind, actionKey, spellKey string, slot int32) error {
		_, err := a.ready(t, a.caio, &playv1.ReadyActionRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Toren"), Kind: kind,
			ActionKey: actionKey, SpellKey: spellKey, SlotLevel: slot, TriggerText: readyTrigger, IdempotencyKey: newKey(),
		})
		return err
	}
	if err := ready(playv1.ReadiedKind_READIED_KIND_ATTACK, row, "", 0); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("ReadyAction(attack) error = %v, want failed_precondition", err)
	}
	if err := ready(playv1.ReadiedKind_READIED_KIND_SPELL, "", row, 1); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("ReadyAction(spell, slot 1) error = %v, want invalid_argument", err)
	}
	if err := ready(playv1.ReadiedKind_READIED_KIND_SPELL, "", row, 0); err != nil {
		t.Fatalf("ReadyAction(spell) error = %v", err)
	}
	after := a.mustOptions(t, a.caio, e, "Toren")
	if o := attackOption(after, longsword); o.GetEnabled() {
		t.Errorf("after Ready: %v, want the action used", o)
	}
	for _, u := range []*user{a.caio, a.master} {
		toren := byLabel(t, a.get(t, u), "Toren")
		if toren.GetConcentrationSpell() != emberKey || toren.GetConcentrationSpellNamePt() != "Lâmina de Brasa" {
			t.Errorf("%s reads the concentration %q (%q), want the held spell", u.id, toren.GetConcentrationSpell(), toren.GetConcentrationSpellNamePt())
		}
		if got := toren.GetReadied().GetActionKey(); got != row {
			t.Errorf("%s reads the readied action %q, want the line: the release names it", u.id, got)
		}
	}
}

// holdBoth has Toren ready the cantrip made with the dagger and Pensantus a Fire Bolt, and leaves the goblin's turn.
func holdBoth(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := cantripFight(t)
	a.mustReady(t, a.caio, a.readySpell(t, e, "Toren", emberKey+"@equipment:dagger", 0, ""))
	e = a.passTo(t, e, "Pensantus")
	a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", fireBolt, 0, ""))
	e = a.passTo(t, e, "Goblin")
	return a, e
}

// Another player and the table screen read of a held weapon cantrip what they read of a held Fire Bolt.
func TestAHeldWeaponCantripIsToldToOthersAsAFireBolt(t *testing.T) {
	t.Parallel()
	a, e := holdBoth(t)
	toren, pens := byLabel(t, a.get(t, a.bia), "Toren"), byLabel(t, a.get(t, a.bia), "Pensantus")
	for name, got := range map[string][2]string{
		"concentration_spell":         {toren.GetConcentrationSpell(), pens.GetConcentrationSpell()},
		"concentration_spell_name_pt": {toren.GetConcentrationSpellNamePt(), pens.GetConcentrationSpellNamePt()},
		"readied":                     {toren.GetReadied().String(), pens.GetReadied().String()},
	} {
		if got[0] != got[1] {
			t.Errorf("Bia reads %s %q of Toren and %q of Pensantus", name, got[0], got[1])
		}
	}
	lines := a.readiedLines(t, a.bia, e, playv1.CombatLogKind_COMBAT_LOG_KIND_ACTION_READIED)
	if len(lines) != 2 {
		t.Fatalf("Bia's readied lines = %v, want two", lines)
	}
	for _, l := range lines {
		if l.GetKey() != lines[0].GetKey() || l.GetSpell() != nil || l.GetReadied() != nil || l.GetConcentrationEndedKey() != "" {
			t.Errorf("Bia's readied line = %v, want the actor alone", l)
		}
	}
	mustNotContain(t, "the table screen", asJSON(t, a.mustGetScreen(t)), "Brasa", emberKey, fireBolt, "Raio de Fogo")
}

// Damage on the holder: the save's prompt and its line name the cantrip, to the owner and the master.
func TestTheConcentrationSaveOnAHeldWeaponCantripNamesTheSpell(t *testing.T) {
	t.Parallel()
	a, e := holdBoth(t)
	hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", d20(19))
	a.h.roller.queue(1)
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), inAppDamage)
	if _, err := a.settle(t, a.master, e, hit.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	for _, u := range []*user{a.caio, a.master} {
		w := a.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
		if got := w.GetConcentrationSave(); got.GetSpellKey() != emberKey || got.GetSpellNamePt() != "Lâmina de Brasa" {
			t.Errorf("%s's prompt names %q (%q), want the cantrip", u.id, got.GetSpellKey(), got.GetSpellNamePt())
		}
	}
	w := a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if _, err := a.resolveConcentration(t, a.caio, e, w.GetId(), concentrationFace(20)); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	for _, u := range []*user{a.caio, a.master} {
		if !strings.Contains(asJSON(t, a.log(t, u, e)), "manteve a concentração em Lâmina de Brasa") {
			t.Errorf("%s's log does not name the cantrip in the save's line", u.id)
		}
	}
	if text := asJSON(t, a.log(t, a.ana, e)); strings.Contains(text, "concentração") || strings.Contains(text, "Brasa") {
		t.Errorf("Ana's log tells of the save on the held spell: %s", text)
	}
}

// A key longer than a spell's is taken at Ready only when it is a cantrip's line of the combatant.
func TestAReadiedKeyOverASpellKeysLengthIsRefused(t *testing.T) {
	t.Parallel()
	a, e := cantripFight(t)
	long := emberKey + "@equipment:" + strings.Repeat("a", 100)
	_, err := a.ready(t, a.caio, a.readySpell(t, e, "Toren", long, 0, ""))
	wantBlockedBy(t, "a long key that is no line", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_READY_ACTION)
}

// The keys kept of an attack take the longest a row can have.
func TestTheAttackKeyColumnsTakeTheLongestRow(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	for _, name := range []string{"pending_damages_key_length", "roll_mode_requests_key_length"} {
		var def string
		if err := a.h.pool.QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, name).Scan(&def); err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !strings.Contains(def, strconv.Itoa(rules.MaxAttackKeyLen)) {
			t.Errorf("%s = %q, want the limit %d", name, def, rules.MaxAttackKeyLen)
		}
	}
}
