package leaktest

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// theatreFight ends the world's combat, which is on a map, and begins one without a map with these NPCs and the
// party. first plays first. ids holds each combatant by its character.
func (w *world) theatreFight(t *testing.T, first *charactersv1.Character, npcs ...*charactersv1.Character) (*playv1.Encounter, map[string]string) {
	t.Helper()
	ctx, m := t.Context(), w.master
	must(m.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	req := &playv1.StartEncounterRequest{CampaignId: w.campaign, IdempotencyKey: newKey(), Name: "Emboscada", Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE}
	for _, c := range npcs {
		req.Participants = append(req.Participants, &playv1.Participant{CharacterId: c.GetId()})
	}
	e := must(m.combat.StartEncounter(ctx, rq(req))).GetEncounter()
	ids := map[string]string{}
	for _, c := range e.GetCombatants() {
		ids[c.GetCharacterId()] = c.GetId()
		face := int32(1)
		if c.GetCharacterId() == first.GetId() {
			face = 20
		}
		must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
			Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: face},
		})))
	}
	w.encounter = must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()}))).GetEncounter()
	return w.encounter, ids
}

// hide sets whether the master keeps the combatant hidden.
func (w *world) hide(combatant string, hidden bool) {
	w.t.Helper()
	must(w.master.combat.SetCombatantHidden(w.t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: combatant, IdempotencyKey: newKey(), Hidden: hidden,
	})))
}

// markBeside is the master's list of who stands beside the combatant, with its cover left at none.
func (w *world) markBeside(combatant string, list ...string) {
	w.t.Helper()
	must(w.master.combat.SetCombatantCover(w.t.Context(), rq(&playv1.SetCombatantCoverRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: combatant, IdempotencyKey: newKey(),
		Cover: playv1.CoverDegree_COVER_DEGREE_NONE, SetBeside: true, BesideIds: list,
	})))
}

const crossbowKey = "equipment:crossbow-light"

// besideCaster is Ana's cleric, with Guiding Bolt and a crossbow, on her turn in a combat without a map against a
// seen creature and a hidden one. The two fights a row compares differ in one thing: whether the hidden creature
// stands beside her.
type besideCaster struct {
	*world
	caster, seen, hidden string
	// needles are what names the hidden creature.
	needles  []string
	crossbow string
}

func newBesideCaster(t *testing.T, hiddenBeside bool) *besideCaster {
	t.Helper()
	w := newWorld(t)
	ctx, m := t.Context(), w.master
	cur := must(m.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.pens.GetId()}))).GetCharacter()
	sheet := w.fullSheet("class:cleric", "race:human", 3)
	full := sheet.GetFull()
	full.Classes[0].Subclass = &charactersv1.ClassLevel_SubclassKey{SubclassKey: "subclass:life"}
	full.BaseScores.Wisdom = 16
	full.PreparedSpellKeys, full.WeaponKeys = []string{"spell:guiding-bolt"}, []string{crossbowKey}
	cleric := must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{CampaignId: w.campaign, CharacterId: cur.GetId(), Revision: cur.GetRevision(), Name: cur.GetName(), Sheet: sheet}))).GetCharacter()
	npc := &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30}
	seen, _ := w.npc("caster-seen", npc)
	hidden, name := w.npc("caster-hidden", npc)
	w.pens = cleric
	_, ids := w.theatreFight(t, cleric, cleric, seen, hidden)
	f := &besideCaster{world: w, caster: ids[cleric.GetId()], seen: ids[seen.GetId()], hidden: ids[hidden.GetId()]}
	f.needles = []string{f.hidden, hidden.GetId(), name}
	w.hide(f.seen, false)
	w.hide(f.hidden, true)
	if hiddenBeside {
		w.markBeside(f.caster, f.hidden)
	}
	w.onTurnOf(f.caster)
	for _, list := range f.options(t, w.ana).GetAttackTargets() {
		if list.GetAttackKey() == crossbowKey || len(list.GetDistances()) > 0 && list.GetAttackKey() != "spell:guiding-bolt" {
			f.crossbow = list.GetAttackKey()
		}
	}
	if f.crossbow == "" {
		t.Fatal("the caster has no crossbow")
	}
	return f
}

func (f *besideCaster) options(t *testing.T, p *person) *playv1.GetTurnOptionsResponse {
	t.Helper()
	return must(p.combat.GetTurnOptions(t.Context(), rq(&playv1.GetTurnOptionsRequest{CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CombatantId: f.caster})))
}

// refusal is what the person is told of a call that must be refused: it names nothing of the hidden creature.
func (f *besideCaster) refusal(t *testing.T, what string, err error) string {
	t.Helper()
	if err == nil {
		t.Fatalf("%s was not refused", what)
	}
	text := connect.CodeOf(err).String() + ": " + err.Error()
	requireClean(t, f.ana.name, "the refusal of "+what, text, f.needles)
	return text
}

// othersReadNothing scans what the other player and the table screen read of the combat.
func (f *besideCaster) othersReadNothing(t *testing.T) {
	t.Helper()
	for _, p := range []*person{f.ana, f.caio} {
		for _, r := range must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: f.campaign, EncounterId: f.encounter.GetId()}))).GetRounds() {
			requireClean(t, p.name, "the log", jsonOf(r), f.needles)
		}
		requireClean(t, p.name, "the combat", jsonOf(must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: f.campaign})))), f.needles)
	}
	screen := jsonOf(must(f.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: f.campaign}))))
	requireClean(t, "the table screen", "the screen", screen, append(slices.Clone(f.needles), "atDistance", `"distances"`))
}

// unnamedSource holds the text to the unnamed source of the roll mode when the hidden creature stands beside the
// caster, and to none when it does not: the control of the comparison.
func unnamedSource(t *testing.T, who, what, text string, hiddenBeside bool) {
	t.Helper()
	if hiddenBeside {
		requireHolds(t, who, what, text, []string{"Outra fonte"})
		return
	}
	requireClean(t, who, what, text, []string{"Outra fonte"})
}
