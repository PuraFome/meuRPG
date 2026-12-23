package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Who reads a charm (RN-10, RN-22). Charmed shows nothing outside: a player's character's is its player's and the
// master's, a monster's is the master's, and why a charm passed over a creature is the master's.

const (
	charmedKey  = "condition:charmed"
	charmedTag  = "saberá que foi enfeitiçado"
	whyNotHuman = "alvo não é humanoide"
)

// charmerSheet makes Pensantus a bard with Charm Person.
func charmerSheet(rt *rollsTable) {
	w, pens := rt.world, rt.pens
	bard := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 16}, RaceKey: "race:human",
		Classes:        []*charactersv1.ClassLevel{{ClassKey: "class:bard", Level: 5}},
		KnownSpellKeys: []string{"spell:charm-person"}, PreparedSpellKeys: []string{"spell:charm-person"}, WeaponKeys: []string{dagger},
	}}}
	must(w.ana.characters.UpdateCharacter(rt.t.Context(), rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: pens.GetId(), Revision: pens.GetRevision(), Name: pens.GetName(), Sheet: bard,
	})))
}

// charmOn is whether p reads the combatant charmed, by its conditions or its effects.
func (rt *rollsTable) charmOn(p *person, label string) bool {
	for _, c := range rt.encounterOf(p).GetCombatants() {
		if c.GetId() == rt.ids[label] {
			return slices.Contains(c.GetConditions(), charmedKey) || len(c.GetEffects()) != 0
		}
	}
	return false
}

func TestACharmAndWhyItPassedOverACreatureReachOnlyWhoMayReadThem(t *testing.T) {
	rt := newRollsTableWith(t, charmerSheet)
	w, m, caio, ana := rt.world, rt.master, rt.caio, rt.ana
	rt.buildRows()
	rt.encounter = rt.encounterOf(m)
	for label, col := range map[string]int32{"Lobo": 7, labelToren: 8, "Bandido": 9} {
		must(m.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{
			CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: 5, Forced: true,
		})))
	}
	rt.toTurn(labelPens)
	// The master's own effect puts the charm on a character and on a monster, so that no save decides the test.
	must(m.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: "spell:charm-person",
		TargetIds: []string{rt.ids[labelToren], rt.ids["Bandido"]}, CasterId: rt.ids[labelPens],
	})))
	// A beast is no humanoid: the cast is passed over whatever its save.
	res := must(ana.combat.CastSpell(t.Context(), rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CasterId: rt.ids[labelPens], SpellKey: "spell:charm-person", Slot: &playv1.SpellSlot{Level: 1},
		Targets: []*playv1.SpellTarget{{CombatantId: rt.ids["Lobo"]}}, IdempotencyKey: newKey(),
	})))
	for _, got := range res.GetCast().GetTargets() {
		if got.GetNoEffectReasonMaster() != "" {
			t.Errorf("the caster's player reads %v, want no reason", got)
		}
	}
	for _, label := range []string{labelToren, "Bandido"} {
		if !rt.charmOn(m, label) {
			t.Fatalf("the master reads no charm on %s: the needle is unreachable", label)
		}
	}
	if !rt.charmOn(caio, labelToren) {
		t.Error("the charmed character's player reads no charm")
	}
	if rt.charmOn(ana, labelToren) || rt.charmOn(ana, "Bandido") || rt.charmOn(caio, "Bandido") {
		t.Error("a player reads a charm that is not their character's")
	}
	screen, err := protojson.Marshal(must(m.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))))
	if err != nil {
		t.Fatalf("marshal the table screen: %v", err)
	}
	for p, needles := range map[string][]string{
		"the caster's player": {charmedKey, charmedTag, whyNotHuman},
		"another player":      {whyNotHuman},
		"the table screen":    {charmedKey, charmedTag, whyNotHuman},
	} {
		text := string(screen)
		if who := map[string]*person{"the caster's player": ana, "another player": caio}[p]; who != nil {
			log, err := protojson.Marshal(rt.logOf(who))
			if err != nil {
				t.Fatalf("marshal the log: %v", err)
			}
			text = string(log)
			if who == ana {
				encounter, err := protojson.Marshal(rt.encounterOf(who))
				if err != nil {
					t.Fatalf("marshal the combat: %v", err)
				}
				text += string(encounter)
			}
		}
		for _, needle := range needles {
			if strings.Contains(text, needle) {
				t.Errorf("%s reads %q", p, needle)
			}
		}
	}
	rt.ask(t, "a charm and a creature it passed over")
}
