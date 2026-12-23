package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A table cantrip that is a weapon attack, in a fight: what the turn offers. The name is invented.

const emberKey = "spell:lamina-de-brasa@mesa"

// cantripFight is a fight where Toren is a fighter 5 (Extra Attack) and wizard 1 with the cantrip, a longsword
// and a dagger, next to a goblin.
func cantripFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		spell := tableSpell("Lâmina de Brasa", 0, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH, tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
		spell.WeaponAttack = &rulesv1.TableSpellWeaponAttack{Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"}}
		if _, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: spell},
		})); err != nil {
			t.Fatalf("CreateTableEntry() error = %v", err)
		}
		res, err := a.caio.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Toren",
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 16, Wisdom: 10, Charisma: 8},
				RaceKey:    "race:human",
				Classes:    []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}, {ClassKey: "class:wizard", Level: 1}},
				WeaponKeys: []string{longsword, "equipment:dagger"}, CantripKeys: []string{emberKey},
				FeatureChoiceKeys: []string{"feature:fighter-fighting-style-defense"},
			}}},
		}))
		if err != nil {
			t.Fatalf("CreateCharacter() error = %v", err)
		}
		a.toren = res.Msg.GetCharacter()
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{rapier}, nil)
	})
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	return a, e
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

// Until the combat side rolls it, an attack with such a line is refused whole: nothing is rolled or spent.
func TestAWeaponAttackCantripIsNotRolledYet(t *testing.T) {
	t.Parallel()
	a, e := cantripFight(t)
	row := emberKey + "@equipment:dagger"
	_, err := a.attack(t, a.caio, e, "Toren", row, "Goblin", d20(15))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "cantrip") {
		t.Fatalf("RollAttack(%s) error = %v, want invalid_argument about the cantrip", row, err)
	}
	if o := attackOption(a.mustOptions(t, a.caio, e, "Toren"), row); !o.GetEnabled() {
		t.Errorf("after the refusal: %v, want the action still free", o)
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
	if got := a.concentrationAs(t, a.caio, "Toren"); got != emberKey {
		t.Errorf("concentration = %q, want the held spell", got)
	}
}
