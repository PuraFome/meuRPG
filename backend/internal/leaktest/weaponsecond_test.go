package leaktest

import (
	"slices"
	"strings"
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

// secondTable is the rolls' table with Toren a wizard too and a visible enemy wizard, both with the cantrip that hurts a
// second creature.
type secondTable struct {
	*rollsTable
	key, npc string
}

func newSecondTable(t *testing.T) *secondTable {
	t.Helper()
	st := &secondTable{npc: "Mago Visivel"}
	st.rollsTable = newRollsTableWith(t, func(rt *rollsTable) {
		w, ctx := rt.world, rt.t.Context()
		st.key = rt.secondCantrip("Lâmina de Teste")
		sheet := w.toren.GetSheet()
		full := sheet.GetFull()
		full.Classes = append(full.Classes, &charactersv1.ClassLevel{ClassKey: "class:wizard", Level: 5})
		full.CantripKeys = []string{st.key}
		full.BaseScores.Intelligence = 14
		w.toren = must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), Revision: w.toren.GetRevision(), Name: w.toren.GetName(), Sheet: sheet,
		}))).GetCharacter()
		created := must(w.master.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: st.npc,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
				RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
				WeaponKeys: []string{dagger}, CantripKeys: []string{st.key},
			}}},
		}))).GetCharacter()
		rt.more = []*playv1.Participant{{CharacterId: created.GetId()}}
	})
	return st
}

func secondInApp(second string) func(*playv1.RollDamageRequest) {
	return func(r *playv1.RollDamageRequest) {
		r.Roll, r.SecondTargetId = &playv1.RollDamageRequest_RollInApp{RollInApp: true}, second
	}
}

func (st *secondTable) hide(t *testing.T, label string, hidden bool) {
	t.Helper()
	must(st.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: st.campaign, EncounterId: st.encounter.GetId(), CombatantId: st.ids[label], IdempotencyKey: newKey(), Hidden: hidden})))
}

// torenAgain passes a whole round, so that Toren has his action again.
func (st *secondTable) torenAgain() {
	st.endTurn(st.master)
	st.toTurn(labelToren)
}

// discard has the master throw away the damages that wait: no turn passes while one does.
func (st *secondTable) discard(t *testing.T, pending ...string) {
	t.Helper()
	for _, id := range pending {
		must(st.master.combat.DiscardPendingDamage(t.Context(), rq(&playv1.DiscardPendingDamageRequest{CampaignId: st.campaign, EncounterId: st.encounter.GetId(), PendingDamageId: id, IdempotencyKey: newKey()})))
	}
}

// unseenNow makes the name and the id of a combatant canaries for every reader but the master, the table screen
// included. The master hid it just now; the returned function takes the canaries back before he shows it again.
func (st *secondTable) unseenNow(label string) (shown func()) {
	before, read := len(st.secrets.list), len(st.got.bodies[st.master.name])
	st.secrets.add(&canary{needle: st.combatantOf(st.master, label).GetLabel(), kind: "hidden-combatant-name"})
	st.secrets.id("hidden-combatant", st.ids[label])
	return func() {
		// The control: the master reads them while the creature is hidden, so every refusal to the others could have failed.
		for _, c := range st.secrets.list[before:] {
			has := func(b []byte) bool { return strings.Contains(string(b), c.needle) }
			if !slices.ContainsFunc(st.got.bodies[st.master.name][read:], has) {
				st.t.Errorf("the master reads %s in no answer since it was hidden: the canary is unreachable", c)
			}
		}
		st.secrets.list = st.secrets.list[:before]
	}
}

// listed says the hit's pending damage lists the creature as a second one.
func listed(p *playv1.PendingDamage, id string) bool {
	return slices.ContainsFunc(p.GetSecondCreatures(), func(c *playv1.SecondCreature) bool { return c.GetCombatantId() == id })
}

func TestTheSecondCreatureOfAWeaponCantripIsToldOnlyWhereItMay(t *testing.T) {
	st := newSecondTable(t)
	st.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	st.hide(t, st.npc, false)
	st.toTurn(labelToren)
	st.beside(t)
	st.picked(t)
	st.waiting(t)
	st.unseenAttacker(t)
	st.hiddenPicked(t)
}

// beside: Toren hits Pensantus with a hidden creature beside him: the list and the refusal say nothing of it.
func (st *secondTable) beside(t *testing.T) {
	t.Helper()
	st.move(t, labelPens, 4, 5)
	st.move(t, "EscondidoB", 5, 5)
	own := st.mustAttack(st.caio, labelToren, st.key+"@"+dagger, labelPens, []int32{19}, nil)
	st.keepReply(t, st.caio, "Caio's attack beside a hidden creature", own)
	st.ask(t, "the list beside a hidden creature")
	refusal := func(id string) string {
		req := &playv1.RollDamageRequest{CampaignId: st.campaign, EncounterId: st.encounter.GetId(), PendingDamageId: own.GetPendingDamage().GetId(), IdempotencyKey: newKey()}
		secondInApp(id)(req)
		_, err := st.caio.combat.RollDamage(t.Context(), rq(req))
		if connect.CodeOf(err) != connect.CodeNotFound {
			t.Fatalf("a second target off the list: error = %v, want not found", err)
		}
		return err.Error()
	}
	if a, b := refusal(st.ids["EscondidoB"]), refusal("018f0000-0000-7000-8000-000000000000"); a != b {
		t.Errorf("a hidden creature is refused as %q, an unknown one as %q", a, b)
	}
	st.keepReply(t, st.caio, "Caio's damage beside a hidden creature", st.damage(st.caio, own.GetPendingDamage().GetId(), secondInApp("")))
	st.discard(t, own.GetPendingDamage().GetId())
}

// picked: the list has a creature in sight and Caio picks it (the control: without it, every refusal above would pass);
// hidden after the roll, it leaves the line of every player.
func (st *secondTable) picked(t *testing.T) {
	t.Helper()
	st.torenAgain()
	hit := st.mustAttack(st.caio, labelToren, st.key+"@"+dagger, "Esqueleto", []int32{19}, nil)
	if !listed(hit.GetPendingDamage(), st.ids["Arbusto"]) {
		t.Fatalf("the list of the hit = %v, want the shrub beside the skeleton", hit.GetPendingDamage().GetSecondCreatures())
	}
	st.keepReply(t, st.caio, "Caio's attack with a list", hit)
	st.keepReply(t, st.caio, "Caio's damage with a second creature", st.damage(st.caio, hit.GetPendingDamage().GetId(), secondInApp(st.ids["Arbusto"])))
	check := func(when string, has bool) {
		t.Helper()
		for _, p := range []*person{st.caio, st.ana} {
			line := st.attackLine(p, labelToren, "Esqueleto")
			if line == nil || (line.GetSecondCreature() != nil) != has {
				t.Errorf("%s, %s reads %v, want the line with the second creature %v", when, p.name, line, has)
			}
		}
	}
	check("at the roll", true)
	st.ask(t, "a second creature in sight")
	st.hide(t, "Arbusto", true)
	shown := st.unseenNow("Arbusto")
	check("hidden later", false)
	st.ask(t, "the second creature hidden later")
	shown()
	st.hide(t, "Arbusto", false)
}

// waiting: the second creature is a player's character, so its damage waits for the master.
func (st *secondTable) waiting(t *testing.T) {
	t.Helper()
	st.torenAgain()
	st.move(t, labelPens, 2, 4)
	hit := st.mustAttack(st.caio, labelToren, st.key+"@"+dagger, "Bandido", []int32{19}, nil)
	rolled := st.damage(st.caio, hit.GetPendingDamage().GetId(), secondInApp(st.ids[labelPens]))
	st.keepReply(t, st.caio, "Caio's damage with a second damage that waits", rolled)
	st.ask(t, "a second damage that waits")
	for _, p := range []*person{st.caio, st.ana} {
		got := st.attackLine(p, labelToren, "Bandido").GetSecondCreature().GetDamage()
		if got.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED || (got.GetRoll() != nil) != (p == st.caio) {
			t.Errorf("%s reads the second damage %v, want it waiting, with the dice for Caio alone", p.name, got)
		}
	}
	st.discard(t, rolled.GetCastPendingDamages()[0].GetId())
}

// unseenAttacker: the enemy the players do not see when it rolls hurts two creatures they do see: they have no line.
func (st *secondTable) unseenAttacker(t *testing.T) {
	t.Helper()
	st.hide(t, st.npc, true)
	shown := st.unseenNow(st.npc)
	st.toTurn(st.npc)
	st.move(t, st.npc, 1, 4)
	hit := st.mustAttack(st.master, st.npc, st.key+"@"+dagger, labelPens, []int32{19, 19}, nil)
	rolled := st.damage(st.master, hit.GetPendingDamage().GetId(), secondInApp(st.ids[labelToren]))
	st.ask(t, "an unseen attacker with a second creature in sight")
	for _, p := range []*person{st.caio, st.ana} {
		if line := st.attackLine(p, st.npc, labelPens); line != nil {
			t.Errorf("%s reads the attack of an unseen enemy: %v", p.name, line)
		}
	}
	st.discard(t, hit.GetPendingDamage().GetId(), rolled.GetCastPendingDamages()[0].GetId())
	shown()
	st.hide(t, st.npc, false)
}

// hiddenPicked: the visible enemy picks a creature the master hides, on the master's eyes: the line of the players has no
// second creature.
func (st *secondTable) hiddenPicked(t *testing.T) {
	t.Helper()
	st.endTurn(st.master)
	st.toTurn(st.npc)
	st.move(t, "EscondidoB", 2, 3)
	hit := st.mustAttack(st.master, st.npc, st.key+"@"+dagger, labelPens, []int32{19}, nil)
	rolled := st.damage(st.master, hit.GetPendingDamage().GetId(), secondInApp(st.ids["EscondidoB"]))
	st.ask(t, "the hidden second creature")
	if len(rolled.GetCastPendingDamages()) != 1 {
		t.Fatalf("the master's damage = %v, want the second creature's row", rolled)
	}
	st.keepReply(t, st.ana, "Ana's log", st.logOf(st.ana))
	st.keepReply(t, st.caio, "Caio's log", st.logOf(st.caio))
	for _, p := range []*person{st.caio, st.ana} {
		if line := st.attackLine(p, st.npc, labelPens); line == nil || line.GetSecondCreature() != nil {
			t.Errorf("%s reads %v, want the line with no second creature", p.name, line)
		}
	}
}
