package leaktest

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// How far the target is in a combat without a map (RN-10, RN-25): with a hidden
// hostile beside the attacker and a hidden ally beside the target, the choices,
// the entries of each distance, the answers and the refusals tell the attacker's
// player, another player and the table screen nothing of either.
func TestTheDistanceOfATargetTellsNothingHidden(t *testing.T) {
	w := newWorld(t)
	ctx, m := t.Context(), w.master
	// The world's own combat is on a map: end it first.
	must(m.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	sheet := &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30}
	giveTorenALongbow(t, w)
	seen, _ := w.npc("distance-seen", sheet)
	hostile, hostileName := w.npc("distance-hostile", sheet)
	ally, allyName := w.npc("distance-ally", sheet)
	// Toren's wolf has Pack Tactics: it fights beside its owner, played by Caio.
	must(m.characters.GiveCreature(ctx, rq(&charactersv1.GiveCreatureRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId(), MonsterKey: "monster:wolf", Name: "Presa"})))
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: "Emboscada", Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE,
		Participants: []*playv1.Participant{{CharacterId: seen.GetId()}, {CharacterId: hostile.GetId()}, {CharacterId: ally.GetId()}},
	}))).GetEncounter()
	ids, wolf := rollDistanceInitiative(t, w, e)
	pens, toren := ids[w.pens.GetId()], ids[w.toren.GetId()]
	target, foe, friend := ids[seen.GetId()], ids[hostile.GetId()], ids[ally.GetId()]
	must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()})))
	must(m.combat.SetCombatantSide(ctx, rq(&playv1.SetCombatantSideRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: friend, IdempotencyKey: newKey(), Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY})))
	for id, hidden := range map[string]bool{target: false, foe: true, friend: true} {
		must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: id, IdempotencyKey: newKey(), Hidden: hidden})))
	}
	for of, list := range map[string][]string{toren: {foe}, target: {friend}} {
		must(m.combat.SetCombatantCover(ctx, rq(&playv1.SetCombatantCoverRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: of, IdempotencyKey: newKey(),
			Cover: playv1.CoverDegree_COVER_DEGREE_NONE, SetBeside: true, BesideIds: list,
		})))
	}
	hidden := []string{foe, friend, hostileName, allyName}
	options := func(p *person, who string) (*playv1.GetTurnOptionsResponse, error) {
		return turnOptions(t, w, p, e.GetId(), who)
	}

	wolfBitesBesideAHiddenAlly(t, w, e.GetId(), wolf, target, friend, hidden)
	passTo(t, w, e.GetId(), toren)

	// The master reads the choices and every creature.
	masters := jsonOf(must2(options(m, toren)))
	requireHolds(t, m.name, "the turn options", masters, []string{`"distances":`, `"atDistance":`, foe, friend})

	// The attacker's player reads the choices and the entries, with the hostile as an unnamed source.
	own := must2(options(w.caio, toren))
	text := jsonOf(own)
	requireHolds(t, w.caio.name, "his turn options", text, []string{`"distances":`, `"atDistance":`, "Outra fonte"})
	requireClean(t, w.caio.name, "his turn options", text, hidden)
	key := firstDistanceKey(t, own, hidden)

	// Another player is refused the options, naming nothing.
	_, err := options(w.ana, toren)
	if err == nil {
		t.Fatal("another player reads the attacker's options")
	}
	requireClean(t, w.ana.name, "her refusal", err.Error(), hidden)
	// Her own options list distances only when she has something to ask, and never the hidden ones.
	requireClean(t, w.ana.name, "her turn options", jsonOf(must2(options(w.ana, pens))), hidden)

	roll := func(p *person, d playv1.AttackDistance, to string) (*playv1.RollAttackResponse, error) {
		return rollAt(t, p, &playv1.RollAttackRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), AttackerId: toren, AttackKey: key, TargetId: to, IdempotencyKey: newKey(),
			Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true}, Distance: d,
		})
	}
	for what, d := range map[string]playv1.AttackDistance{"beyond": playv1.AttackDistance_ATTACK_DISTANCE_BEYOND, "a distance that is none": 99} {
		_, err := roll(w.caio, d, target)
		if err == nil {
			t.Fatalf("%s was not refused", what)
		}
		requireClean(t, w.caio.name, what, err.Error(), hidden)
	}
	// A hidden creature named as the target is as one that is not there, whatever the distance.
	_, err = roll(w.caio, playv1.AttackDistance_ATTACK_DISTANCE_BEYOND, friend)
	if err == nil {
		t.Fatal("the hidden ally was attacked")
	}
	requireClean(t, w.caio.name, "the refusal of a hidden target", err.Error(), hidden)

	res := must2(roll(w.caio, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH, target))
	answer := jsonOf(res)
	requireClean(t, w.caio.name, "his roll", answer, hidden)
	requireCleanLogs(t, w, e.GetId(), hidden)
	screen := jsonOf(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))))
	requireClean(t, "the table screen", "the screen", screen, append(slices.Clone(hidden), "atDistance", `"distances"`))
	if !strings.Contains(answer, "Outra fonte") {
		t.Errorf("his roll holds no \"Outra fonte\", so the scan proves nothing: %s", answer)
	}
}

// giveTorenALongbow adds the longbow to Toren's sheet: a ranged weapon lists distances.
func giveTorenALongbow(t *testing.T, w *world) {
	t.Helper()
	ctx, m := t.Context(), w.master
	cur := must(m.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	full := cur.GetSheet()
	full.GetFull().WeaponKeys = []string{"equipment:longbow"}
	must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{CampaignId: w.campaign, CharacterId: cur.GetId(), Revision: cur.GetRevision(), Name: cur.GetName(), Sheet: full})))
}

// rollDistanceInitiative types everyone's initiative: the wolf first, then Toren. It returns the combatants'
// ids by character, and the wolf's.
func rollDistanceInitiative(t *testing.T, w *world, e *playv1.Encounter) (map[string]string, string) {
	t.Helper()
	ctx, m := t.Context(), w.master
	ids, wolf := map[string]string{}, ""
	for _, c := range e.GetCombatants() {
		if c.GetLabel() == "Presa" {
			wolf = c.GetId()
		} else {
			ids[c.GetCharacterId()] = c.GetId()
		}
		face := int32(1)
		switch {
		case c.GetId() == wolf:
			face = 20
		case c.GetCharacterId() == w.toren.GetId():
			face = 18
		}
		must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
			Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: face},
		})))
	}
	return ids, wolf
}

// turnOptions is the combatant's turn options as the person reads them.
func turnOptions(t *testing.T, w *world, p *person, encounter, who string) (*playv1.GetTurnOptionsResponse, error) {
	t.Helper()
	res, err := p.combat.GetTurnOptions(t.Context(), rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: encounter, CombatantId: who}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// rollAt is the person's attack roll.
func rollAt(t *testing.T, p *person, req *playv1.RollAttackRequest) (*playv1.RollAttackResponse, error) {
	t.Helper()
	res, err := p.combat.RollAttack(t.Context(), rq(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// wolfBitesBesideAHiddenAlly is the Pack Tactics case: the attacker is a wolf of the player's, and the only
// ally beside its target is hidden.
func wolfBitesBesideAHiddenAlly(t *testing.T, w *world, encounter, wolf, target, friend string, hidden []string) {
	t.Helper()
	ctx, m := t.Context(), w.master
	must(m.combat.SetCombatantCover(ctx, rq(&playv1.SetCombatantCoverRequest{
		CampaignId: w.campaign, EncounterId: encounter, CombatantId: target, IdempotencyKey: newKey(),
		Cover: playv1.CoverDegree_COVER_DEGREE_NONE, SetBeside: true, BesideIds: []string{friend},
	})))
	wolfOptions := must2(turnOptions(t, w, w.caio, encounter, wolf))
	text := jsonOf(wolfOptions)
	requireHolds(t, w.caio.name, "the wolf's turn options", text, []string{"Outra fonte"})
	requireClean(t, w.caio.name, "the wolf's turn options", text, hidden)
	bite := must(w.caio.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
		CampaignId: w.campaign, EncounterId: encounter, AttackerId: wolf, AttackKey: wolfOptions.GetAttackTargets()[0].GetAttackKey(), TargetId: target,
		IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true},
	})))
	answer := jsonOf(bite)
	requireHolds(t, w.caio.name, "the wolf's roll", answer, []string{"Outra fonte", "ROLL_MODE_ADVANTAGE"})
	requireClean(t, w.caio.name, "the wolf's roll", answer, hidden)
}

// firstDistanceKey is the first attack of the options that lists distances; no list names a hidden creature.
func firstDistanceKey(t *testing.T, own *playv1.GetTurnOptionsResponse, hidden []string) string {
	t.Helper()
	key := ""
	for _, list := range own.GetAttackTargets() {
		if key == "" && len(list.GetDistances()) > 0 {
			key = list.GetAttackKey()
		}
		for _, tg := range list.GetTargets() {
			if got := tg.GetCombatantId(); slices.Contains(hidden, got) {
				t.Errorf("%s lists the hidden %s", list.GetAttackKey(), got)
			}
		}
	}
	return key
}

// requireCleanLogs checks that no round of the log, as either player reads it, names a hidden creature.
func requireCleanLogs(t *testing.T, w *world, encounter string, hidden []string) {
	t.Helper()
	ctx := t.Context()
	for _, p := range []*person{w.caio, w.ana} {
		for _, r := range must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: encounter}))).GetRounds() {
			logs := jsonOf(r)
			requireClean(t, p.name, "the log", logs, hidden)
		}
	}
}

// passTo passes the turns until the combatant's.
func passTo(t *testing.T, w *world, encounter, who string) {
	t.Helper()
	ctx, m := t.Context(), w.master
	for range 12 {
		e := must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
		if e.GetCurrentCombatantId() == who {
			return
		}
		must(m.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: encounter, ExpectedCombatantId: e.GetCurrentCombatantId(), IdempotencyKey: newKey(), DiscardPendingDamage: true})))
	}
	t.Fatalf("the turn of %s never came", who)
}

func must2[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
