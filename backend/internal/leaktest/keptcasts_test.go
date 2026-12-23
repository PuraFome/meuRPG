package leaktest

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A concentration that outlives its combat leaves a cast (spell_casts) that only who saw its caster in the combat reads
// (RN-10): in the list, the log and the stream's hints. These tests need the database.

const keptSpell = "spell:shield-of-faith"

// keptFight is a second combat on the fog map: Toren (Caio's character), an NPC only Ana sees and an NPC the master hid.
type keptFight struct {
	*world
	encounter          string
	toren, seen, unmet *playv1.Combatant
}

// acolyte makes an NPC cleric that may cast Shield of Faith, on the square of the fog map.
func (w *world) acolyte(name string, col, row int) *charactersv1.Character {
	made := must(w.master.characters.CreateCharacter(w.t.Context(), rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: w.secrets.public(name), Sheet: clericSheet(),
	}))).GetCharacter()
	w.place(w.fogMap, made.GetId(), col, row)
	return made
}

func clericSheet() *charactersv1.CharacterSheet {
	return &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 10, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 10}, RaceKey: "race:human",
		Classes:           []*charactersv1.ClassLevel{{ClassKey: "class:cleric", Level: 3, Subclass: &charactersv1.ClassLevel_SubclassKey{SubclassKey: "subclass:life"}}},
		PreparedSpellKeys: []string{keptSpell},
	}}}
}

// newKeptFight ends the world's combat and starts another with the casters. The Mage Armor on Toren ends in between: the
// table reads it, and everyone would be told as it went home with the second combat.
func newKeptFight(t *testing.T) *keptFight {
	t.Helper()
	w := newWorld(t)
	ctx := t.Context()
	m := w.master
	must(m.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	(&keptFight{world: w}).endEffect(t, w.toren.GetId(), "spell:mage-armor")
	must(m.play.AdjustCharacterVitals(ctx, rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: w.pens.GetId(), IdempotencyKey: newKey(), ExpectedRevision: m.revisionOf(w, w.pens.GetId()), HitPointsCurrent: proto.Int32(7),
	})))
	now := must(m.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: now.GetId(), Revision: now.GetRevision(), Name: now.GetName(), Sheet: clericSheet(),
	})))
	seen, unmet := w.acolyte("kept-seen", 6, 8), w.acolyte("kept-unmet", 5, 7)
	shown := false
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: w.secrets.public("kept-encounter"), MapPointId: w.pts["battle"].GetId(),
		Participants: []*playv1.Participant{{CharacterId: seen.GetId(), Hidden: &shown}, {CharacterId: unmet.GetId()}},
	}))).GetEncounter()
	for _, c := range e.GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER {
			must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
				CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
				Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 12},
			})))
		}
	}
	e = w.pinNPCInitiatives(e.GetId())
	e = must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()}))).GetEncounter()
	return &keptFight{world: w, encounter: e.GetId(), toren: w.combatantOf(e, w.toren.GetId()), seen: w.combatantOf(e, seen.GetId()), unmet: w.combatantOf(e, unmet.GetId())}
}

// squareOf is the square the combatant is on now.
func (f *keptFight) squareOf(t *testing.T, cb *playv1.Combatant) (col, row int32) {
	t.Helper()
	e := must(f.master.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: f.campaign}))).GetEncounter()
	i := slices.IndexFunc(e.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == cb.GetId() })
	return e.GetCombatants()[i].GetCol(), e.GetCombatants()[i].GetRow()
}

// beside has the master move the combatant to the square above the other's.
func (f *keptFight) beside(t *testing.T, cb, other *playv1.Combatant) {
	t.Helper()
	col, row := f.squareOf(t, other)
	f.placeForced(f.master, f.encounter, placement{id: cb.GetId(), col: col, row: row - 1})
}

// castOnSelf has the caster cast Shield of Faith on itself.
func (f *keptFight) castOnSelf(t *testing.T, caster *playv1.Combatant) {
	t.Helper()
	f.castOn(t, caster, caster)
}

// castOn passes turns until the caster's and has the master cast Shield of Faith for it on the target.
func (f *keptFight) castOn(t *testing.T, caster, target *playv1.Combatant) {
	t.Helper()
	ctx := t.Context()
	for range 60 {
		cur := must(f.master.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: f.campaign}))).GetEncounter()
		if cur.GetCurrentCombatantId() == caster.GetId() {
			must(f.master.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
				CampaignId: f.campaign, EncounterId: f.encounter, CasterId: caster.GetId(), SpellKey: keptSpell, Slot: &playv1.SpellSlot{Level: 1},
				Targets: []*playv1.SpellTarget{{CombatantId: target.GetId()}}, IdempotencyKey: newKey(),
			})))
			return
		}
		must(f.master.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: f.campaign, EncounterId: f.encounter, IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
	t.Fatal("the caster's turn never came")
}

// sawInCombat says p reads the combatant in the running combat.
func (f *keptFight) sawInCombat(t *testing.T, p *person, cb *playv1.Combatant) bool {
	t.Helper()
	e := must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: f.campaign}))).GetEncounter()
	return slices.ContainsFunc(e.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == cb.GetId() })
}

func (f *keptFight) end(t *testing.T) {
	t.Helper()
	must(f.master.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: f.campaign, EncounterId: f.encounter, IdempotencyKey: newKey()})))
}

// keptBy are the casts of Shield of Faith p reads, in the running ones and in the log, by the caster's name.
func (f *keptFight) keptBy(t *testing.T, p *person) (active, log map[string]*playv1.OutsideCast) {
	t.Helper()
	res := must(p.casting.ListSpellCasts(t.Context(), rq(&playv1.ListSpellCastsRequest{CampaignId: f.campaign})))
	byName := func(in []*playv1.OutsideCast) map[string]*playv1.OutsideCast {
		out := map[string]*playv1.OutsideCast{}
		for _, c := range in {
			if c.GetSpellKey() == keptSpell {
				out[c.GetCasterName()] = c
			}
		}
		return out
	}
	return byName(res.GetActive()), byName(res.GetLog())
}

// sightings says, for the master and each player, which casters they read in the running combat, by name.
func (f *keptFight) sightings(t *testing.T, casters []*playv1.Combatant) map[*person]map[string]bool {
	t.Helper()
	out := map[*person]map[string]bool{}
	for _, p := range []*person{f.master, f.ana, f.caio} {
		out[p] = map[string]bool{}
		for _, cb := range casters {
			out[p][cb.GetLabel()] = f.sawInCombat(t, p, cb)
		}
	}
	return out
}

// wantReads checks that the list and the log of each reader hold the casts of exactly the casters they saw.
func (f *keptFight) wantReads(t *testing.T, casters []*playv1.Combatant, saw map[*person]map[string]bool) {
	t.Helper()
	for p, want := range saw {
		active, log := f.keptBy(t, p)
		for _, cb := range casters {
			name := cb.GetLabel()
			if (active[name] != nil) != want[name] || (log[name] != nil) != want[name] {
				t.Errorf("%s: the cast of %s is in the list %v and the log %v, want %v", p.name, name, active[name] != nil, log[name] != nil, want[name])
			}
		}
	}
}

// A player reads a cast left by a combat exactly when they read its caster there: the caster's own player, another
// player, a caster one player does not see in the fog, a hidden one, and a player out of a private scene when it was cast.
func TestRN10_ACastLeftByACombatIsReadByWhoSawItsCaster(t *testing.T) {
	f := newKeptFight(t)
	ctx := t.Context()
	f.setSceneTo(f.caio) // Ana is out of the scene while the spells are cast
	for _, cb := range []*playv1.Combatant{f.toren, f.seen, f.unmet} {
		f.castOnSelf(t, cb)
	}
	casters := []*playv1.Combatant{f.toren, f.seen, f.unmet}
	saw := f.sightings(t, casters)
	if !saw[f.ana][f.seen.GetLabel()] || saw[f.caio][f.seen.GetLabel()] || saw[f.ana][f.unmet.GetLabel()] || !saw[f.caio][f.toren.GetLabel()] {
		t.Fatalf("the fixture does not see as the test assumes: %v", saw)
	}
	f.end(t)
	f.setSceneTo(f.ana, f.caio)
	f.wantReads(t, casters, saw)

	// A later change of the cast Caio does not read is not told to him, and it is not found for him.
	mine, _ := f.keptBy(t, f.master)
	ana, caio := f.watchStream(f.ana), f.watchStream(f.caio)
	f.settle(ana, caio)
	a, c := ana.count(), caio.count()
	id := mine[f.seen.GetLabel()].GetId()
	_, err := f.caio.casting.EndActiveSpell(ctx, rq(&playv1.EndActiveSpellRequest{CampaignId: f.campaign, CastId: id, IdempotencyKey: newKey()}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("Caio ending a cast he does not read: error = %v, want not_found", err)
	}
	must(f.master.casting.EndActiveSpell(ctx, rq(&playv1.EndActiveSpellRequest{CampaignId: f.campaign, CastId: id, IdempotencyKey: newKey()})))
	f.settle(ana, caio)
	if !castsHinted(ana, a) || castsHinted(caio, c) {
		t.Errorf("after the end of the cast: Ana hinted %v, Caio hinted %v; want Ana alone", castsHinted(ana, a), castsHinted(caio, c))
	}
}

// The end of a combat tells the casts changed to who reads the new cast, and to nobody else.
func TestRN10_TheHintOfACastLeftByACombatReachesOnlyItsReaders(t *testing.T) {
	for name, tc := range map[string]struct {
		caster func(*keptFight) *playv1.Combatant
		ana    bool
	}{
		"a caster one player does not see": {func(f *keptFight) *playv1.Combatant { return f.seen }, true},
		"a hidden caster":                  {func(f *keptFight) *playv1.Combatant { return f.unmet }, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newKeptFight(t)
			f.castOnSelf(t, tc.caster(f))
			master, ana, caio := f.watchStream(f.master), f.watchStream(f.ana), f.watchStream(f.caio)
			f.settle(master, ana, caio)
			m, a, c := master.count(), ana.count(), caio.count()
			f.end(t)
			f.settle(master, ana, caio)
			if !castsHinted(master, m) || castsHinted(ana, a) != tc.ana || castsHinted(caio, c) {
				t.Errorf("hinted: master %v, Ana %v, Caio %v; want true, %v, false", castsHinted(master, m), castsHinted(ana, a), castsHinted(caio, c), tc.ana)
			}

			// The master ending the casting by its effect tells the same people.
			m, a, c = master.count(), ana.count(), caio.count()
			f.endEffectOfKept(t, tc.caster(f).GetCharacterId())
			f.settle(master, ana, caio)
			if !castsHinted(master, m) || castsHinted(ana, a) != tc.ana || castsHinted(caio, c) {
				t.Errorf("after ending the casting: master %v, Ana %v, Caio %v; want true, %v, false", castsHinted(master, m), castsHinted(ana, a), castsHinted(caio, c), tc.ana)
			}
		})
	}
}

// endEffectOfKept has the master end, outside the combat, the casting of the effect on the character.
func (f *keptFight) endEffectOfKept(t *testing.T, characterID string) {
	t.Helper()
	f.endEffect(t, characterID, keptSpell)
}

// endEffect has the master end, outside a combat, the casting of the spell with an effect on the character.
func (f *keptFight) endEffect(t *testing.T, characterID, spell string) {
	t.Helper()
	effects := must(f.master.lasting.ListCharacterEffects(t.Context(), rq(&playv1.ListCharacterEffectsRequest{CampaignId: f.campaign}))).GetEffects()
	i := slices.IndexFunc(effects, func(e *playv1.CharacterEffect) bool {
		return e.GetCharacterId() == characterID && e.GetSourceKey() == spell
	})
	if i < 0 {
		t.Fatalf("no effect of %s in %v", spell, effects)
	}
	must(f.master.lasting.EndLastingEffect(t.Context(), rq(&playv1.EndLastingEffectRequest{
		CampaignId: f.campaign, EffectId: effects[i].GetId(), Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_CONCENTRATION_GROUP, IdempotencyKey: newKey(),
	})))
}

// A bestiary monster's NPC carries the creature's name: nothing a player reads after the combat names it.
func TestRN20_ARenamedMonstersConcentrationNamesNoCreature(t *testing.T) {
	f := newKeptFight(t)
	ctx := t.Context()
	res := must(f.master.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: f.campaign, EncounterId: f.encounter, IdempotencyKey: newKey(),
		CreatureKey: "monster:acolyte", Name: f.secrets.public("kept-monk"), Hidden: proto.Bool(false),
	})))
	cur := res.GetEncounter()
	i := slices.IndexFunc(cur.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == res.GetCombatantIds()[0] })
	monk := cur.GetCombatants()[i]
	f.beside(t, monk, f.seen) // in Ana's sight, so that somebody would read a cast it left
	if !f.sawInCombat(t, f.ana, monk) {
		t.Fatal("Ana does not see the monster the test needs her to")
	}
	for range 60 {
		cur = must(f.master.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: f.campaign}))).GetEncounter()
		if cur.GetCurrentCombatantId() == monk.GetId() {
			break
		}
		must(f.master.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: f.campaign, EncounterId: f.encounter, IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
	must(f.master.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: f.campaign, EncounterId: f.encounter, CasterId: monk.GetId(), SpellKey: "spell:bless", Slot: &playv1.SpellSlot{Level: 1},
		Targets: []*playv1.SpellTarget{{CombatantId: monk.GetId()}}, IdempotencyKey: newKey(),
	})))
	f.end(t)
	for _, p := range []*person{f.master, f.ana, f.caio} {
		if got := must(p.casting.ListSpellCasts(ctx, rq(&playv1.ListSpellCastsRequest{CampaignId: f.campaign}))).GetActive(); slices.ContainsFunc(got, func(c *playv1.OutsideCast) bool { return c.GetSpellKey() == "spell:bless" }) {
			t.Errorf("%s reads a cast left by a monster: %v", p.name, got)
		}
		if p == f.master {
			continue
		}
		body, err := protojson.Marshal(must(p.casting.ListSpellCasts(ctx, rq(&playv1.ListSpellCastsRequest{CampaignId: f.campaign}))))
		if err != nil {
			t.Fatalf("marshal the casts: %v", err)
		}
		if strings.Contains(string(body), "Acólito") {
			t.Errorf("%s reads the creature of a renamed monster: %s", p.name, body)
		}
	}
}

// A target that some player did not see in the combat is not named on the cast it leaves, to anybody.
func TestRN10_ACastLeftByACombatNamesNoTargetThatAPlayerDidNotSee(t *testing.T) {
	f := newKeptFight(t)
	if f.sawInCombat(t, f.caio, f.seen) {
		t.Fatal("Caio sees the NPC the test needs him not to")
	}
	// A player's character targets only what its player sees: the NPC comes to Toren for the cast, then goes back.
	col, row := f.squareOf(t, f.seen)
	f.beside(t, f.seen, f.toren)
	f.castOn(t, f.toren, f.seen)
	f.placeForced(f.master, f.encounter, placement{id: f.seen.GetId(), col: col, row: row})
	if f.sawInCombat(t, f.caio, f.seen) || !f.sawInCombat(t, f.ana, f.seen) {
		t.Fatal("back on its square, the NPC is not seen by Ana alone")
	}
	f.end(t)
	for _, p := range []*person{f.master, f.ana, f.caio} {
		active, _ := f.keptBy(t, p)
		c := active[f.toren.GetLabel()]
		if c == nil || len(c.GetTargets()) != 0 {
			t.Errorf("%s reads %v, want Toren's cast with no target", p.name, c)
		}
	}
}

// Game time that ends a cast a combat left tells the casts changed to who reads it, and to nobody else.
func TestRN10_GameTimeThatEndsACastLeftByACombatReachesOnlyItsReaders(t *testing.T) {
	f := newKeptFight(t)
	f.castOnSelf(t, f.seen)
	f.end(t)
	master, ana, caio := f.watchStream(f.master), f.watchStream(f.ana), f.watchStream(f.caio)
	f.settle(master, ana, caio)
	m, a, c := master.count(), ana.count(), caio.count()
	must(f.master.lasting.AdvanceGameTime(t.Context(), rq(&playv1.AdvanceGameTimeRequest{CampaignId: f.campaign, Seconds: 3600, IdempotencyKey: newKey()})))
	f.settle(master, ana, caio)
	if active, _ := f.keptBy(t, f.master); len(active) != 0 {
		t.Errorf("running casts = %v, want none", active)
	}
	if !castsHinted(master, m) || !castsHinted(ana, a) || castsHinted(caio, c) {
		t.Errorf("hinted: master %v, Ana %v, Caio %v; want true, true, false", castsHinted(master, m), castsHinted(ana, a), castsHinted(caio, c))
	}
}
