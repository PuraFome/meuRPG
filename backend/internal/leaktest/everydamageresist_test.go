package leaktest

import (
	"strings"
	"testing"
	"unicode"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// An NPC's immunity to fire is the master's alone (RN-10, RN-20) whatever deals the fire: a hell hound takes none of a
// trap's, of a burning effect's and of a Hellish Rebuke's, and the players read each as they would on a creature with no
// immunity, with no step and no word of it. The master's reads are the positive control.
func TestAnNPCsResistanceToDamageThatIsNoAttackIsTheMastersAlone(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	m := w.master
	sheet := w.fullSheet("class:fighter", "race:tiefling", 9)
	must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: w.toren.GetId(), Revision: w.toren.GetRevision(), Name: w.toren.GetName(), Sheet: sheet,
	})))
	hidden := false
	name := w.secrets.public("vis-cao")
	hound := must(m.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CreatureKey: "monster:hell-hound", Count: 1, Name: name, Hidden: &hidden,
	}))).GetCombatantIds()[0]
	toren := w.combatant(w.toren).GetId()
	label := ""
	for _, c := range m.currentEncounter(w).GetCombatants() {
		if c.GetId() == hound {
			label = c.GetLabel()
		}
	}
	w.placeForced(m, w.encounter.GetId(), placement{toren, 6, 8}, placement{hound, 7, 8}) // beside Pensantus, so both players see the hound

	fireTrapOn(w, hound)
	burn(w, toren, hound)
	rebuke(t, w, toren, hound)

	trap, effect := fireLines(w, m)
	if len(trap) != 1 || trap[0] != 0 || len(effect) != 1 || effect[0] != 0 {
		t.Fatalf("the master reads the trap's %v and the effect's %v, want one 0 each (the positive control)", trap, effect)
	}
	for _, p := range []*person{w.ana, w.caio} {
		trap, effect := fireLines(w, p)
		if len(trap) != 1 || trap[0] < 2 || len(effect) != 1 || effect[0] < 2 {
			t.Errorf("%s reads the trap's %v and the effect's %v, want the 2 dice as rolled", p.name, trap, effect)
		}
		wantNothingKept(w, p, "hound", saidOfTheHound(w, p, toren, hound))
		// The rebuke's line names no amount to a player.
		lines := rebukeLines(w, p)
		if len(lines) == 0 || strings.IndexFunc(strings.ReplaceAll(strings.Join(lines, " "), label, ""), unicode.IsDigit) >= 0 {
			t.Errorf("%s reads the rebuke as %q, want a line with no number", p.name, lines)
		}
	}
	if lines := rebukeLines(w, m); !strings.Contains(strings.Join(lines, " "), "; 0 de fogo.") {
		t.Fatalf("the master reads the rebuke as %q, want 0 of fire (the positive control)", lines)
	}
}

// wantNothingKept fails for what a player reads of a creature that says it resists or is immune, or how a damage
// was worked out.
func wantNothingKept(w *world, p *person, creature string, said []string) {
	w.t.Helper()
	for _, text := range said {
		for _, word := range []string{"imunidade", "resistência a ", `"steps"`, "amountaftersteps"} {
			if strings.Contains(strings.ToLower(text), word) {
				w.t.Errorf("%s reads %q of the %s: %s", p.name, word, creature, text)
			}
		}
	}
}

// saidOfTheHound is what the person reads of the hound: its combatant and the log's lines that name it. The line of
// its own bite on Toren is left out: what it says of resistance is Toren's.
func saidOfTheHound(w *world, p *person, toren, hound string) []string {
	w.t.Helper()
	enc := must(p.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
	var out []string
	for _, c := range enc.GetCombatants() {
		if c.GetId() == hound {
			out = append(out, jsonOf(c))
		}
	}
	for _, e := range w.logOfPerson(p) {
		if e.GetActorId() == hound && e.GetTargetId() == toren {
			continue
		}
		if said := jsonOf(e); strings.Contains(said, hound) {
			out = append(out, said)
		}
	}
	return out
}

// rebukeLines are the Hellish Rebuke's lines the person reads.
func rebukeLines(w *world, p *person) []string {
	w.t.Helper()
	var out []string
	for _, e := range w.logOfPerson(p) {
		if said := e.GetReactionTextPt(); strings.Contains(said, "Repreensão Infernal") {
			out = append(out, said)
		}
	}
	return out
}

// A zone's damage is the same: a deva resists the radiant damage of Spirit Guardians, and its players read the dice
// as rolled, with no step of it.
func TestAnNPCsResistanceToAZonesDamageIsTheMastersAlone(t *testing.T) {
	w := newWorld(t)
	pens, deva := w.guardiansOverADeva()
	master := zoneAmounts(w, w.master)
	if len(master) != 1 {
		t.Fatalf("the master reads the zone's amounts %v, want one", master)
	}
	for _, p := range []*person{w.ana, w.caio} {
		if got := zoneAmounts(w, p); len(got) != 1 || got[0] <= master[0] {
			t.Errorf("%s reads the zone's amounts %v, want the dice as rolled, above the master's %d", p.name, got, master[0])
		}
		wantNothingKept(w, p, "deva", saidOfTheHound(w, p, pens, deva))
	}
}

// guardiansOverADeva has Ana's cleric cast Spirit Guardians with a deva inside, and passes to the deva's turn.
func (w *world) guardiansOverADeva() (pens, deva string) {
	w.t.Helper()
	ctx, m := w.t.Context(), w.master
	sheet := w.fullSheet("class:cleric", "race:gnome", 5)
	sheet.GetFull().BaseScores.Wisdom = 16
	sheet.GetFull().PreparedSpellKeys = []string{"spell:spirit-guardians"}
	must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: w.pens.GetId(), Revision: w.pens.GetRevision(), Name: w.pens.GetName(), Sheet: sheet,
	})))
	hidden := false
	deva = must(m.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CreatureKey: "monster:deva", Count: 1, Name: w.secrets.public("vis-anjo"), Hidden: &hidden,
	}))).GetCombatantIds()[0]
	cleric := w.combatant(w.pens)
	w.placeForced(m, w.encounter.GetId(), placement{cleric.GetId(), 12, 13}, placement{deva, 11, 12})
	w.passTurnsTo(cleric.GetId())
	if cast := w.auraCast(cleric); !cast.ok() {
		w.t.Fatalf("Ana's cast: status %d %s", cast.status, cast.body)
	}
	w.passTurnsTo(deva)
	return cleric.GetId(), deva
}

// zoneAmounts are the amounts of the Spirit Guardians' damage lines the person reads.
func zoneAmounts(w *world, p *person) []int32 {
	w.t.Helper()
	var out []int32
	for _, e := range w.logOfPerson(p) {
		if fx := e.GetEffect(); fx.GetSourceKey() == "spell:spirit-guardians" && fx.GetAmount() > 0 {
			out = append(out, fx.GetAmount())
		}
	}
	return out
}

// fireTrapOn fires a fire trap on the target.
func fireTrapOn(w *world, target string) {
	w.t.Helper()
	m := w.master
	pit := w.point(w.fogMap, mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, "Fogo", "Fogo", 14, 14, func(r *mapsv1.CreateMapPointRequest) {
		r.Trap = &mapsv1.TrapSpec{NoticeDc: 30, FindDc: 30, AreaSize: 1, Trigger: rulesv1.TrapTrigger_TRAP_TRIGGER_ENTER, Effect: &rulesv1.TrapEffect{
			Damage: []*rulesv1.TrapDamage{{Dice: "2d6", DamageTypeKey: "damage-type:fire"}},
		}}
	})
	must(m.play.FireTrap(w.t.Context(), rq(&playv1.FireTrapRequest{CampaignId: w.campaign, MapId: w.fogMap, PointId: pit.GetId(), TargetIds: []string{target}, IdempotencyKey: newKey()})))
}

// burn puts the web's fire on the hound and passes the turns until it burns.
func burn(w *world, toren, hound string) {
	w.t.Helper()
	m := w.master
	must(m.lasting.AddLastingEffect(w.t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: "effect:web-fire", TargetIds: []string{hound}, CasterId: toren,
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: toren},
		Audience: playv1.EffectAudience_EFFECT_AUDIENCE_ALL,
	})))
	w.passTurnsTo(toren)
	w.passTurnsTo(hound)
}

// rebuke has the hound bite Toren, who answers with a Hellish Rebuke that the hound saves against or not.
func rebuke(t *testing.T, w *world, toren, hound string) {
	t.Helper()
	ctx, m := t.Context(), w.master
	opts := must(m.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: hound})))
	key := ""
	for _, a := range opts.GetOptions().GetAttacks() {
		if a.GetEnabled() && a.GetAttack().GetKey() != "" && a.GetAttack().GetSaveDc() == 0 {
			key = a.GetAttack().GetKey()
			break
		}
	}
	if key == "" {
		t.Fatal("the hell hound has no attack to make")
	}
	hit := must(m.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), AttackerId: hound, AttackKey: key, TargetId: toren, IdempotencyKey: newKey(),
		D20Faces: []int32{19, 19}, // two dice: the hound fights beside others
	}))).GetPendingDamage().GetId()
	must(m.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), PendingDamageId: hit, IdempotencyKey: newKey(), Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true}})))
	must(m.combat.ApplyPendingDamage(ctx, rq(&playv1.ApplyPendingDamageRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), PendingDamageId: hit, IdempotencyKey: newKey()})))
	first := windowOfKind(w.caio, w, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE)
	if first == nil {
		t.Fatal("the tiefling has no Hellish Rebuke window after the damage")
	}
	must(w.caio.combat.AnswerReaction(ctx, rq(&playv1.AnswerReactionRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), WindowId: first.GetId(), Answer: playv1.ReactionChoice_REACTION_CHOICE_USE, UseRacial: true, IdempotencyKey: newKey(),
	})))
	second := windowOfKind(m, w, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE)
	must(m.combat.AnswerReaction(ctx, rq(&playv1.AnswerReactionRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), WindowId: second.GetId(), Answer: playv1.ReactionChoice_REACTION_CHOICE_USE,
		Roll: &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}, IdempotencyKey: newKey(),
	})))
}

// fireLines are the amounts of the trap's and the effect's damage lines the person reads.
func fireLines(w *world, p *person) (trap, effect []int32) {
	w.t.Helper()
	log := must(p.combat.ListCombatLog(w.t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()})))
	for _, r := range log.GetRounds() {
		for _, e := range r.GetEntries() {
			for _, c := range e.GetTrap().GetCaught() {
				for _, d := range c.GetDamages() {
					trap = append(trap, d.GetAmount())
				}
			}
			if e.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE {
				effect = append(effect, e.GetEffect().GetAmount())
			}
		}
	}
	return trap, effect
}
