package leaktest

import (
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The attack of a cantrip made with a weapon when it is not all in sight (RN-10, RN-20): the attack, the damage it
// leaves pending and its log line. A hidden NPC strikes Pensantus with one: its spell is told to the master alone, the
// target's player and the third one read nothing of it. Toren strikes a creature with another, by the master's hand, and
// the master hides it before the damage is rolled: no player reads of the creature from then, his player reads the spell
// of his own sheet, and nobody else reads it. The TV reads neither (tvScreenLogRead).

const (
	unseenCantrip = "Lâmina Quorvax4321"
	heroCantrip   = "Lâmina Zorvak4321"
)

func (rt *rollsTable) weaponCantrip(name string) string {
	return must(rt.master.table.CreateTableEntry(rt.t.Context(), rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: rt.campaign, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: &rulesv1.TableSpell{
			NamePt: name, Level: 0, SchoolKey: "school:evocation",
			CastingTime: &rulesv1.TableSpellCastingTime{Unit: rulesv1.CastingTimeUnit_CASTING_TIME_UNIT_ACTION, Amount: 1},
			Range:       &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH},
			Duration:    &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_INSTANTANEOUS},
			Components:  &rulesv1.TableSpellComponents{Verbal: true},
			ClassKeys:   []string{"class:wizard"}, DescPt: []string{"Uma magia da mesa."},
			Target:       &rulesv1.TableSpellTarget{Kind: rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE},
			WeaponAttack: &rulesv1.TableSpellWeaponAttack{Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"}},
		}},
	}))).GetEntry().GetKey()
}

func TestAWeaponCantripOfAHiddenAttackerOrTargetIsNotTold(t *testing.T) {
	var npcKey, heroKey, npc string
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		w, ctx := rt.world, rt.t.Context()
		npcKey, heroKey = rt.weaponCantrip(unseenCantrip), rt.weaponCantrip(heroCantrip)
		sheet := w.toren.GetSheet()
		full := sheet.GetFull()
		full.Classes = append(full.Classes, &charactersv1.ClassLevel{ClassKey: "class:wizard", Level: 1})
		full.CantripKeys = []string{heroKey}
		full.BaseScores.Intelligence = 14
		w.toren = must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), Revision: w.toren.GetRevision(), Name: w.toren.GetName(), Sheet: sheet,
		}))).GetCharacter()
		npc = w.secrets.marker("hid-Vulto")
		created := must(w.master.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: npc,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
				RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
				WeaponKeys: []string{dagger}, CantripKeys: []string{npcKey},
			}}},
		}))).GetCharacter()
		rt.more = []*playv1.Participant{{CharacterId: created.GetId()}}
	})
	w, m, caio, ana := rt.world, rt.master, rt.caio, rt.ana
	for _, needle := range []string{"Quorvax4321", "quorvax4321"} {
		w.secrets.add(&canary{needle: needle, kind: "unseen-cantrip"})
	}
	for _, needle := range []string{"Zorvak4321", "zorvak4321"} {
		w.secrets.add(&canary{needle: needle, kind: "cantrip-on-a-hidden-target", readers: names([]*person{caio})})
	}
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()

	// The hidden NPC on Pensantus.
	rt.toTurn(npc)
	must(m.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[npc], IdempotencyKey: newKey(), Col: 9, Row: 10, Forced: true})))
	hit := rt.mustAttack(m, npc, npcKey+"@"+dagger, labelPens, []int32{19, 19}, nil)
	rt.ask(t, "the hidden attacker's hit")
	rolled := rt.damage(m, hit.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_RollInApp{RollInApp: true} })
	rt.ask(t, "the hidden attacker's damage")
	// The master reads the spell in the answers: the canaries are reachable.
	if !strings.Contains(rolled.String(), "Quorvax4321") {
		t.Fatalf("the master's damage = %v, want the spell's part", rolled)
	}

	// Toren on a creature the master hides before the damage is rolled: a player's character cannot attack one its player
	// does not see, whoever acts. Nothing is read between the attack and the hiding.
	rt.toTurn(labelToren)
	own := rt.mustAttack(m, labelToren, heroKey+"@"+dagger, "Esqueleto", []int32{19}, nil)
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids["Esqueleto"], IdempotencyKey: newKey(), Hidden: true})))
	w.secrets.add(&canary{needle: rt.combatantOf(m, "Esqueleto").GetLabel(), kind: "hidden-combatant-name"})
	w.secrets.id("hidden-combatant", rt.ids["Esqueleto"])
	rt.ask(t, "the hit on a hidden target")
	rolled = rt.damage(m, own.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_RollInApp{RollInApp: true} })
	rt.ask(t, "the damage of a hidden target")
	if !strings.Contains(rolled.String(), "Zorvak4321") || !rt.got.holdsNeedle(m, "Zorvak4321") {
		t.Fatalf("the master does not read the spell: %v", rolled)
	}
	rt.keepReply(t, caio, "Toren's options", rt.optionsOf(caio, labelToren))
	rt.keepReply(t, ana, "Ana's log", rt.logOf(ana))
}
