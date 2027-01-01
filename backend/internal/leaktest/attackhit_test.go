package leaktest

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// hitsOf are the attack_hit events the stream has after the first n, without their ids, which differ between worlds.
func hitsOf(sw *streamWatcher, n int) []*playv1.WatchGameSessionResponse_AttackHit {
	var out []*playv1.WatchGameSessionResponse_AttackHit
	for _, ev := range sw.since(n) {
		if h := ev.GetAttackHit(); h != nil {
			c := proto.Clone(h).(*playv1.WatchGameSessionResponse_AttackHit)
			c.Id = ""
			out = append(out, c)
		}
	}
	return out
}

// What the temporary hit points took from a blow on Toren reaches the master in the answer of the apply and Caio in his
// hit: another player, the table screen and every list read nothing of it, and nobody but the master repeats his apply.
func TestWhatTemporaryHitPointsTookFromAHitIsTheTargetsAndTheMasters(t *testing.T) {
	const temp, blow = 817, 821
	w := newWorld(t)
	w.withoutFog()
	toren, bandit := w.banditsTurn()
	id := w.banditsBlow(toren, bandit)
	must(w.master.play.AdjustCharacterVitals(t.Context(), rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: w.toren.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.toren.GetId()),
		HitPointsTemporary: proto.Int32(temp),
	})))
	caio, ana := w.watchStream(w.caio), w.watchStream(w.ana)
	tv := w.watchTV(w.master)
	w.settle(caio, ana)
	fromCaio, fromAna := caio.count(), ana.count()

	req := &playv1.ApplyPendingDamageRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), PendingDamageId: id, IdempotencyKey: newKey(), Amount: proto.Int32(blow)}
	res := must(w.master.combat.ApplyPendingDamage(t.Context(), rq(req)))
	w.settle(caio, ana)
	if got := res.GetPendingDamage().GetTemporaryTaken(); got != temp {
		t.Errorf("the master reads %d, want %d", got, temp)
	}
	if hits := hitsOf(caio, fromCaio); len(hits) != 1 || hits[0].GetTemporaryTaken() != temp {
		t.Errorf("Caio hears %v, want one hit with %d", hits, temp)
	}
	if hits := hitsOf(ana, fromAna); len(hits) != 0 {
		t.Errorf("Ana hears %v", hits)
	}
	for _, s := range eventsAfter(ana, fromAna) {
		if contains([]byte(s), "temporaryTaken") {
			t.Errorf("Ana's stream sends %s", s)
		}
	}
	requireContentless(t, tv, []string{"temporaryTaken", "attackHit"})
	options := func(p *person, of *playv1.Combatant) string {
		return jsonOf(must(p.combat.GetTurnOptions(t.Context(), rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: of.GetId()}))))
	}
	if anyHolds(w.reads(w.ana), "temporaryTaken") || contains([]byte(options(w.ana, w.combatant(w.pens))), "temporaryTaken") {
		t.Error("Ana reads the field")
	}
	if anyHolds(w.reads(w.caio), "temporaryTaken") || contains([]byte(options(w.master, bandit)), "temporaryTaken") {
		t.Error("a list carries the field")
	}
	if screen := protojsonText(w.readScreen(t, "after the blow", w.tvReader(), nil)); contains([]byte(screen), "temporaryTaken") {
		t.Error("the table screen carries the field")
	}
	for _, p := range []*person{w.ana, w.caio} {
		if _, err := p.combat.ApplyPendingDamage(t.Context(), rq(req)); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s repeating the master's apply: error = %v, want permission denied", p.name, err)
		}
	}
}

// spellBlowOnToren has an enemy wizard, seen or hidden, cast a spell with a saving throw at Toren, and the master apply
// its damage: it returns what Caio's stream sent of the hit.
func spellBlowOnToren(t *testing.T, hidden bool) []*playv1.WatchGameSessionResponse_AttackHit {
	t.Helper()
	const spell = "spell:blight"
	w := newWorld(t)
	w.withoutFog()
	ctx, m := t.Context(), w.master
	wizard := must(m.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Vulto",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: w.fullSheet("class:wizard", "race:human", 9).GetFull().GetBaseScores(), RaceKey: "race:human",
			Classes:        []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 9}},
			KnownSpellKeys: []string{spell}, PreparedSpellKeys: []string{spell},
		}}},
	}))).GetCharacter()
	w.scriptD20(ownFace)
	e := must(m.combat.AddCombatants(ctx, rq(&playv1.AddCombatantsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), Participants: []*playv1.Participant{{CharacterId: wizard.GetId(), Hidden: &hidden}},
	}))).GetEncounter()
	w.encounter = e
	toren, caster := w.combatant(w.toren), w.combatant(wizard)
	w.placeForced(m, e.GetId(), placement{toren.GetId(), 12, 14}, placement{caster.GetId(), 13, 14})
	w.passTurnsTo(caster.GetId())
	caio := w.watchStream(w.caio)
	w.settle(caio)
	from := caio.count()
	cast := must(m.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), CasterId: caster.GetId(), SpellKey: spell, Slot: &playv1.SpellSlot{Level: 4}, IdempotencyKey: newKey(),
		Targets: []*playv1.SpellTarget{{CombatantId: toren.GetId()}},
	})))
	pending := cast.GetCast().GetPendingDamages()
	if len(pending) != 1 {
		t.Fatalf("the cast = %v, want one damage on Toren", cast.GetCast())
	}
	must(m.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: pending[0].GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
	})))
	w.applyBlow(pending[0].GetId(), 11)
	w.settle(caio)
	return hitsOf(caio, from)
}

// A spell with a saving throw names nobody: its target's player hears the same hit from a caster they see and from one
// the master hid.
func TestAHitWithNoAttackRollIsTheSameFromASeenAndAHiddenCaster(t *testing.T) {
	seen, hidden := spellBlowOnToren(t, false), spellBlowOnToren(t, true)
	if len(seen) != 1 || len(hidden) != 1 {
		t.Fatalf("Caio hears %v and %v, want one hit in each", seen, hidden)
	}
	if !proto.Equal(seen[0], hidden[0]) {
		t.Errorf("the seen caster's hit = %v, the hidden one's = %v", seen[0], hidden[0])
	}
	if !seen[0].GetNoAttackRoll() || seen[0].GetActorLabel() != "" {
		t.Errorf("the hit = %v, want nobody's name and no attack roll", seen[0])
	}
}
