package leaktest

import (
	"slices"
	"strconv"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A reaction's line follows the log's rule for a hidden combatant whichever side of it is hidden: a Counterspell against a
// caster the master hid is a line of the reactor's own player and of the master, then and after the caster is shown again.
func TestRN10_AReactionLineFollowsTheRuleForAHiddenOtherSide(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	m := w.master
	mage := w.reactionFight()
	sheet := w.fullSheet("class:wizard", "race:human", 5)
	sheet.GetFull().PreparedSpellKeys = []string{"spell:counterspell"}
	now := must(m.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: now.GetId(), Revision: now.GetRevision(), Name: now.GetName(), Sheet: sheet,
	})))
	toren := w.combatant(w.toren)
	w.passTurnsTo(mage.GetId())
	must(m.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CasterId: mage.GetId(), SpellKey: "spell:magic-missile", Slot: &playv1.SpellSlot{Level: 1},
		IdempotencyKey: newKey(), Targets: []*playv1.SpellTarget{{CombatantId: toren.GetId(), Darts: 3}},
	})))
	win := windowOfKind(w.caio, w, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if win == nil {
		t.Fatal("Caio has no Counterspell window")
	}
	setHidden := func(hidden bool) {
		must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: mage.GetId(), IdempotencyKey: newKey(), Hidden: hidden})))
	}
	setHidden(true)
	ana := w.watchStream(w.ana)
	w.settle(ana)
	n := ana.count()
	must(m.combat.AnswerReaction(ctx, rq(&playv1.AnswerReactionRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), WindowId: win.GetId(), Answer: playv1.ReactionChoice_REACTION_CHOICE_USE,
		Slot: &playv1.SpellSlot{Level: 3}, IdempotencyKey: newKey(),
	})))
	w.settle(ana)
	for _, ev := range ana.since(n) {
		if contains([]byte(protojsonText(ev)), mage.GetId()) {
			t.Errorf("Ana's stream names the hidden caster: %v", ev)
		}
	}

	const line = "Contramágica"
	log := func(p *person) []byte { return w.reads(p)[1].body }
	check := func(when string) {
		t.Helper()
		for _, p := range []*person{m, w.caio} {
			if !contains(log(p), line) {
				t.Errorf("%s: %s does not read the reaction's line: %s", when, p.name, log(p))
			}
		}
		if contains(log(w.ana), line) {
			t.Errorf("%s: Ana reads the line of a reaction against a hidden caster: %s", when, log(w.ana))
		}
		tv := must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))
		if contains([]byte(protojsonText(tv)), line) {
			t.Errorf("%s: the table screen shows the line", when)
		}
	}
	check("while the caster is hidden")
	setHidden(false)
	check("after the caster is shown")
}

// A concentration save follows the same rule: what dealt the damage is the other side of its line. With the damager shown, Ana
// reads the line and is told the log changed, which is the control.
func TestRN10_AConcentrationSavesLineFollowsTheRuleForAHiddenDamager(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		t.Run("damager hidden "+strconv.FormatBool(hidden), func(t *testing.T) { concentrationLineOf(t, hidden) })
	}
}

func concentrationLineOf(t *testing.T, hidden bool) {
	t.Helper()
	w := newWorld(t)
	ctx := t.Context()
	m := w.master
	fog := false // so that Ana sees the fight
	must(m.maps.SetMapFog(ctx, rq(&mapsv1.SetMapFogRequest{CampaignId: w.campaign, MapId: w.fogMap, FogEnabled: &fog})))
	toren, bandit := w.banditsTurn()
	setHidden := func(h bool) {
		must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: bandit.GetId(), IdempotencyKey: newKey(), Hidden: h})))
	}
	setHidden(hidden)
	w.hurtToren(toren, bandit)
	win := windowOfKind(w.caio, w, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if win == nil {
		t.Fatal("Caio has no concentration save to roll")
	}
	ana := w.watchStream(w.ana)
	w.settle(ana)
	n := ana.count()
	must(w.caio.combat.ResolveConcentrationSave(ctx, rq(&playv1.ResolveConcentrationSaveRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), WindowId: win.GetId(), IdempotencyKey: newKey(), Roll: &playv1.ResolveConcentrationSaveRequest_D20Face{D20Face: 20},
	})))
	w.settle(ana)
	told := slices.ContainsFunc(ana.since(n), func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetCombatLogChanged() != nil })
	if told == hidden {
		t.Errorf("Ana is told the log changed = %v", told)
	}
	w.checkConcentrationLine(t, "at the save", !hidden)
	setHidden(false)
	w.checkConcentrationLine(t, "after the damager is shown", !hidden)
}

// checkConcentrationLine checks who reads the line of the save that was kept: the master and its roller always, Ana and the table
// screen only when others may.
func (w *world) checkConcentrationLine(t *testing.T, when string, others bool) {
	t.Helper()
	const kept = "manteve a concentração em"
	for p, want := range map[*person]bool{w.master: true, w.caio: true, w.ana: others} {
		if got := contains(w.reads(p)[1].body, kept); got != want {
			t.Errorf("%s: %s reads the save's line = %v, want %v", when, p.name, got, want)
		}
	}
	tv := must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))
	if !others && contains([]byte(protojsonText(tv)), kept) {
		t.Errorf("%s: the table screen shows the line", when)
	}
}
