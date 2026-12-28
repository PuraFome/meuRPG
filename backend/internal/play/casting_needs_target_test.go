package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A spell for a willing creature, one that helps whoever takes it, waits for somebody before anything is spent.

const (
	hasteKey          = "spell:haste"
	levitateKey       = "spell:levitate"
	waterBreathingKey = "spell:water-breathing"
	tableHelpKey      = "spell:pressa-de-teste@mesa"
)

// newHelpersParty has Pensantus, a wizard 5, with Haste, Levitate, Water Breathing and a table spell that helps one creature.
func newHelpersParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		sp := tableSpell("Pressa de Teste", 1, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH,
			tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
		sp.Concentration = true
		sp.Duration = &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_TIMED, Amount: 1, Unit: rulesv1.SpellDurationUnit_SPELL_DURATION_UNIT_MINUTE, UpTo: true}
		sp.Effect = &rulesv1.TableSpellEffect{Conditions: []string{"condition:invisible"}, Visibility: rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC}
		if err := addTableSpell(t, a, sp); err != nil {
			t.Fatalf("CreateTableEntry() error = %v", err)
		}
		book := []string{hasteKey, levitateKey, waterBreathingKey, tableHelpKey}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, nil, book, book)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, []string{maceKey}, []string{sacredFlame}, nil,
			[]string{cureWounds})
	})
}

func TestAHelpingSpellWithNobodyIsRefusedOutsideAFight(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		spell  string
		slot   int32
		ritual bool
	}{"Haste": {hasteKey, 3, false}, "a table's spell": {tableHelpKey, 1, false}, "a ritual": {waterBreathingKey, 0, true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newHelpersParty(t)
			var slot *playv1.SpellSlot
			if tc.slot > 0 {
				slot = slotOfLevel(tc.slot)
			}
			_, err := a.castOut(t, a.ana, a.pens, tc.spell, slot, tc.ritual, nil)
			wantRefusal(t, name+" with nobody", err, connect.CodeInvalidArgument, "this spell needs a target")
			if got := usedSlots(a.vitals(t, a.pens), max(tc.slot, 1)); got != 0 {
				t.Errorf("slots used = %d, want 0", got)
			}
			if got := a.casts(t, a.master); len(got.GetActive()) != 0 {
				t.Errorf("casts = %v, want none", got.GetActive())
			}
		})
	}
}

// Levitate takes a creature or an object: it goes on with nobody.
func TestASpellForACreatureOrAnObjectGoesOnWithNobody(t *testing.T) {
	t.Parallel()
	a := newHelpersParty(t)
	a.mustCastOut(t, a.ana, a.pens, levitateKey, slotOfLevel(2), false, nil)
}

func TestAHelpingSpellWithNobodyIsRefusedInAFight(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		spell string
		slot  int32
	}{"Haste": {hasteKey, 3}, "a table's spell": {tableHelpKey, 1}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newHelpersParty(t)
			e := a.castersFight(t, 1)
			_, err := a.cast(t, a.ana, e, "Pensantus", tc.spell, slotOfLevel(tc.slot), nil, noCastRoll)
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Errorf("CastSpell with nobody error = %v, want invalid_argument", err)
			}
			if got := usedSlots(a.vitals(t, a.pens), tc.slot); got != 0 {
				t.Errorf("slots used = %d, want 0", got)
			}
			if got := byLabel(t, a.get(t, a.master), "Pensantus").GetConcentrationSpell(); got != "" {
				t.Errorf("concentration = %q, want none", got)
			}
		})
	}
}
