package leaktest

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The second creature of a weapon cantrip (#868, RN-10): the list, the refusal, the pending damage and the line, with a
// creature the master hides beside the target, the hidden one picked by a visible NPC's cantrip, and an unseen attacker.
// Every read of every person (and the TV) is checked for the hidden creature's id and name.

func (rt *rollsTable) secondCantrip(name string) string {
	return must(rt.master.table.CreateTableEntry(rt.t.Context(), rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: rt.campaign, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: &rulesv1.TableSpell{
			NamePt: name, Level: 0, SchoolKey: "school:evocation",
			CastingTime: &rulesv1.TableSpellCastingTime{Unit: rulesv1.CastingTimeUnit_CASTING_TIME_UNIT_ACTION, Amount: 1},
			Range:       &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH},
			Duration:    &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_INSTANTANEOUS},
			Components:  &rulesv1.TableSpellComponents{Verbal: true},
			ClassKeys:   []string{"class:wizard"}, DescPt: []string{"Uma magia da mesa."},
			Target: &rulesv1.TableSpellTarget{Kind: rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE},
			WeaponAttack: &rulesv1.TableSpellWeaponAttack{Second: &rulesv1.TableSpellSecondCreature{
				WithinFt: 5,
				Damage:   &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:fire", PerTier: "1d8", AddsModifier: true},
			}},
		}},
	}))).GetEntry().GetKey()
}

func (rt *rollsTable) move(t *testing.T, label string, col, row int32) {
	t.Helper()
	must(rt.master.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: row, Forced: true})))
}

func TestTheSecondCreatureOfAWeaponCantripIsToldOnlyWhereItMay(t *testing.T) {
	var key string
	const npc = "Mago Visivel"
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		w, ctx := rt.world, rt.t.Context()
		key = rt.secondCantrip("Lâmina de Teste")
		sheet := w.toren.GetSheet()
		full := sheet.GetFull()
		full.Classes = append(full.Classes, &charactersv1.ClassLevel{ClassKey: "class:wizard", Level: 5})
		full.CantripKeys = []string{key}
		full.BaseScores.Intelligence = 14
		w.toren = must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), Revision: w.toren.GetRevision(), Name: w.toren.GetName(), Sheet: sheet,
		}))).GetCharacter()
		created := must(w.master.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: npc,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
				RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
				WeaponKeys: []string{dagger}, CantripKeys: []string{key},
			}}},
		}))).GetCharacter()
		rt.more = []*playv1.Participant{{CharacterId: created.GetId()}}
	})
	m, caio, ana := rt.master, rt.caio, rt.ana
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	inApp := func(second string) func(*playv1.RollDamageRequest) {
		return func(r *playv1.RollDamageRequest) {
			r.Roll, r.SecondTargetId = &playv1.RollDamageRequest_RollInApp{RollInApp: true}, second
		}
	}
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[npc], IdempotencyKey: newKey(), Hidden: false})))
	hidden := rt.ids["EscondidoB"]

	// Toren hits Pensantus with the hidden creature beside him: the list and the refusal say nothing of it.
	rt.toTurn(labelToren)
	rt.move(t, labelPens, 4, 5)
	rt.move(t, "EscondidoB", 5, 5)
	own := rt.mustAttack(caio, labelToren, key+"@"+dagger, labelPens, []int32{19}, nil)
	rt.ask(t, "the list beside a hidden creature")
	refusal := func(id string) string {
		req := &playv1.RollDamageRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), PendingDamageId: own.GetPendingDamage().GetId(), IdempotencyKey: newKey()}
		inApp(id)(req)
		_, err := caio.combat.RollDamage(t.Context(), rq(req))
		if connect.CodeOf(err) != connect.CodeNotFound {
			t.Fatalf("a second target off the list: error = %v, want not found", err)
		}
		return err.Error()
	}
	if a, b := refusal(hidden), refusal("018f0000-0000-7000-8000-000000000000"); a != b {
		t.Errorf("a hidden creature is refused as %q, an unknown one as %q", a, b)
	}
	rt.damage(caio, own.GetPendingDamage().GetId(), inApp(""))

	// The visible NPC picks the hidden creature, on the master's eyes: the line of the players has no second creature.
	rt.toTurn(npc)
	rt.move(t, npc, 3, 5)
	hit := rt.mustAttack(m, npc, key+"@"+dagger, labelPens, []int32{19}, nil)
	rolled := rt.damage(m, hit.GetPendingDamage().GetId(), inApp(hidden))
	rt.ask(t, "the hidden second creature")
	if len(rolled.GetCastPendingDamages()) != 1 {
		t.Fatalf("the master's damage = %v, want the second creature's row", rolled)
	}
	rt.keepReply(t, ana, "Ana's log", rt.logOf(ana))
	rt.keepReply(t, caio, "Caio's log", rt.logOf(caio))

	// The same with the attacker unseen.
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[npc], IdempotencyKey: newKey(), Hidden: true})))
	rt.ask(t, "the attacker hidden after")
}
