package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The other cases of a concentration that outlives its combat (casting_outlast.go). These tests need the database.

// activeCasts are the running casts u reads.
func (a *armed) activeCasts(t *testing.T, u *user) []*playv1.OutsideCast {
	t.Helper()
	return a.casts(t, u).GetActive()
}

// oneActive is the only running cast u reads, which must be of the spell and concentrating.
func (a *armed) oneActive(t *testing.T, u *user, spell string) *playv1.OutsideCast {
	t.Helper()
	all := a.activeCasts(t, u)
	if len(all) != 1 || all[0].GetSpellKey() != spell || !all[0].GetConcentrating() {
		t.Fatalf("running casts = %v, want one concentration on %s", all, spell)
	}
	return all[0]
}

// setRound moves the running combat to the round.
func (a *armed) setRound(t *testing.T, e *playv1.Encounter, round int) {
	t.Helper()
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE encounters SET round = $2 WHERE id = $1`, e.GetId(), round); err != nil {
		t.Fatalf("set the round: %v", err)
	}
}

// blessing starts a fight and has Brisa cast Bless on Toren and Pensantus.
func (a *armed) blessing(t *testing.T) *playv1.Encounter {
	t.Helper()
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren", "Pensantus"), noCastRoll)
	return e
}

func TestAnAreaSpellKeepsItsConcentrationAndLeavesItsAreaWithTheCombat(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 7), nil)
	c.endCombat(t, c.get(t, c.master))
	if got := c.oneActive(t, c.caio, moonbeamKey).GetDurationSeconds(); got != 60 {
		t.Errorf("Moonbeam has %d seconds left, want 60", got)
	}
	res := c.adjustVitals(t, c.toren, hpIs(c.vitals(t, c.toren).GetHitPointsCurrent()-12))
	if res.GetConcentrationDc() != 10 {
		t.Errorf("concentration DC = %d, want 10", res.GetConcentrationDc())
	}
	c.zoneFight(t)
	e := c.get(t, c.master)
	if zs := zonesOf(e, moonbeamKey); len(zs) != 0 {
		t.Errorf("the next combat has the areas %v, want none", zs)
	}
	if got := byLabel(t, e, "Toren").GetConcentrationSpell(); got != moonbeamKey {
		t.Errorf("Toren concentrates on %q, want %q", got, moonbeamKey)
	}
}

func TestACarriedSpellWithNothingTimedLosesTheRoundsOfTheCombat(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		round int
		left  int32 // 0: the cast is over
	}{"some time left": {4, 42}, "none left": {11, 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newBlessParty(t)
			a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens})
			e := a.closeFight(t)
			if _, err := a.h.pool.Exec(t.Context(), `DELETE FROM combatant_states WHERE source_key = $1`, blessKey); err != nil {
				t.Fatalf("drop the effects: %v", err)
			}
			a.setRound(t, e, tc.round)
			a.endCombat(t, e)
			all := a.activeCasts(t, a.master)
			if tc.left == 0 {
				if len(all) != 0 {
					t.Errorf("running casts = %v, want none", all)
				}
			} else if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != tc.left {
				t.Errorf("Bless has %d seconds left, want %d", got, tc.left)
			}
		})
	}
}

func TestASummonWithNoTimeLeftIsDismissedWithTheCombat(t *testing.T) {
	t.Parallel()
	a := newBarkSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
	}
	a.setRound(t, e, 700)
	a.endCombat(t, e)
	if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 0 || len(a.activeCasts(t, a.master)) != 0 {
		t.Errorf("after 700 rounds Sálvia has %d creatures and casts %v, want none", n, a.activeCasts(t, a.master))
	}
}

func TestASummonCastInACombatHasItsRowAndACreatureHasNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		sql  string
		want int // running casts after the combat
	}{
		"the caster's summon": {`UPDATE combatants SET concentration_spell = concentration_spell WHERE encounter_id = $1 AND $2 <> ''`, 1},
		// Only the wolves hold a spell: a creature leaves no cast, although its character is the caster's.
		"a creature alone": {`UPDATE combatants SET concentration_spell = CASE WHEN kind = 'creature' THEN $2 END WHERE encounter_id = $1`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newBarkSummoners(t)
			e := a.toSalvia(t, a.summonersFight(t))
			if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
				t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
			}
			if _, err := a.h.pool.Exec(t.Context(), tc.sql, e.GetId(), blessKey); err != nil {
				t.Fatalf("set the concentrations: %v", err)
			}
			a.endCombat(t, e)
			if all := a.activeCasts(t, a.master); len(all) != tc.want {
				t.Fatalf("running casts = %v, want %d", all, tc.want)
			}
			if tc.want == 1 && a.oneActive(t, a.bia, conjureAnimals).GetDurationSeconds() != 3600 {
				t.Error("Conjure Animals does not have its 3600 seconds left")
			}
		})
	}
}

func TestAReadiedSpellLeavesNoCastAfterTheCombat(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustReady(t, a.bia, a.readySpell(t, e, "Brisa", blessKey, 1, "Toren"))
	a.endCombat(t, e)
	if all := a.activeCasts(t, a.master); len(all) != 0 {
		t.Errorf("running casts = %v, want none", all)
	}
}

func TestACarriedSpellCastAgainHasTheNewCastsRow(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	first := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens}).GetCast().GetId()
	e := a.blessing(t)
	a.endCombat(t, e)
	if got := a.oneActive(t, a.bia, blessKey).GetId(); got == first {
		t.Error("the running cast is the one brought into the combat, want the new one")
	}
	a.wantBlessRows(t, "after the recast", 1)
}

func TestACarriedSpellComesBackWithTheTimeItHasLeft(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	first := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens}).GetCast().GetId()
	e := a.closeFight(t)
	a.setRound(t, e, 4)
	a.endCombat(t, e)
	got := a.oneActive(t, a.bia, blessKey)
	if got.GetId() != first || got.GetDurationSeconds() <= 0 || got.GetDurationSeconds() >= 60 {
		t.Errorf("the carried cast = %s with %d seconds, want %s with less than 60", got.GetId(), got.GetDurationSeconds(), first)
	}
}

func TestASessionEndedWithTheCombatOpenKeepsTheConcentration(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	a.blessing(t)
	a.endSession(t)
	a.master.start(t, a.campaignID)
	a.oneActive(t, a.bia, blessKey)
	a.wantBlessRows(t, "after the session ended", 1)
}

// acolyte is an NPC cleric the table keeps, who may cast Shield of Faith.
func (a *armed) acolyte(t *testing.T) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 10, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 10}, RaceKey: "race:human",
		Classes:           []*charactersv1.ClassLevel{{ClassKey: "class:cleric", Level: 3, Subclass: &charactersv1.ClassLevel_SubclassKey{SubclassKey: "subclass:life"}}},
		PreparedSpellKeys: []string{shieldOfFaithKey},
	}}}
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Acolito", Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Acolito) error = %v", err)
	}
	return made.Msg.GetCharacter()
}

// acolyteFight starts a combat with count copies of the NPC next to the party.
func (a *armed) acolyteFight(t *testing.T, npc *charactersv1.Character, count int32) *playv1.Encounter {
	t.Helper()
	labels, rolls := []string{"Acolito"}, []int{20}
	at := map[string][2]int32{"Toren": {3, 3}, "Pensantus": {5, 3}, "Brisa": {4, 4}}
	if count == 2 {
		labels, rolls = []string{"Acolito 1", "Acolito 2"}, []int{20, 19}
	}
	for i, l := range labels {
		at[l] = [][2]int32{{4, 3}, {4, 2}}[i]
	}
	return a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: npc.GetId(), Count: count}}, npcRolls: rolls,
		players: map[string]int32{"Toren": 5, "Pensantus": 4, "Brisa": 3}, reveal: labels, at: at,
	})
}

func TestAnNPCsConcentrationOutlivesItsCombatAndForgetsAnErasedAccount(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	npc := a.acolyte(t)
	e := a.acolyteFight(t, npc, 1)
	a.mustCast(t, a.master, e, "Acolito", shieldOfFaithKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
	a.endCombat(t, e)
	for _, u := range []*user{a.master, a.ana} {
		got := a.oneActive(t, u, shieldOfFaithKey)
		if !got.GetCasterIsNpc() || len(got.GetTargets()) != 1 {
			t.Errorf("%s reads %v, want the NPC's cast on Toren", u.id, got)
		}
	}
	// Somebody who joins the table after the combat did not see the caster in it.
	late := a.h.newUser("Dani")
	a.h.join(a.master, a.campaignID, late)
	if all := a.activeCasts(t, late); len(all) != 0 {
		t.Errorf("a player who joined after the combat reads %v", all)
	}
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE spell_casts SET read_by = ARRAY[$1, $2]::UUID[]`, a.bia.id, a.caio.id); err != nil {
		t.Fatalf("set the readers: %v", err)
	}
	if all := a.activeCasts(t, a.ana); len(all) != 0 {
		t.Errorf("Ana reads %v, a cast that does not list her", all)
	}
	if _, err := a.h.pool.Exec(t.Context(), `DELETE FROM users WHERE id = $1`, a.bia.id); err != nil {
		t.Fatalf("erase the account: %v", err)
	}
	var kept []string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT read_by::TEXT[] FROM spell_casts`).Scan(&kept); err != nil || len(kept) != 1 || kept[0] != a.caio.id {
		t.Errorf("read_by = %v (error %v), want Caio alone", kept, err)
	}
}

func TestAnNPCsKeptConcentrationGoesIntoTheNextCombatAndEndsWithARest(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	npc := a.acolyte(t)
	e := a.acolyteFight(t, npc, 1)
	a.mustCast(t, a.master, e, "Acolito", shieldOfFaithKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
	a.endCombat(t, e)
	id := a.oneActive(t, a.master, shieldOfFaithKey).GetId()
	e = a.acolyteFight(t, npc, 1)
	if got := byLabel(t, a.get(t, a.master), "Acolito").GetConcentrationSpell(); got != shieldOfFaithKey {
		t.Errorf("in the next combat the NPC concentrates on %q, want %q", got, shieldOfFaithKey)
	}
	a.endCombat(t, e)
	if got := a.oneActive(t, a.master, shieldOfFaithKey).GetId(); got != id {
		t.Errorf("after the next combat the cast is %s, want %s", got, id)
	}
	if _, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_SHORT, IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("TakeRest(short) error = %v", err)
	}
	if all := a.activeCasts(t, a.master); len(all) != 0 {
		t.Errorf("running casts after the rest = %v, want none", all)
	}
}

// Copies of one NPC share a character: the one with the most time left has the cast, and what the other held ends.
func TestTheCopyWithTheMostTimeLeftKeepsTheNPCsConcentration(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.acolyteFight(t, a.acolyte(t), 2)
	for label, target := range map[string]string{"Acolito 1": "Toren", "Acolito 2": "Pensantus"} {
		e = a.passTo(t, e, label)
		a.mustCast(t, a.master, e, label, shieldOfFaithKey, slotOfLevel(1), a.at(t, target), noCastRoll)
	}
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatant_states SET ends_round = 5 WHERE source_id = $1`, a.id(t, "Acolito 1")); err != nil {
		t.Fatalf("shorten the first copy's spell: %v", err)
	}
	a.endCombat(t, e)
	got := a.oneActive(t, a.master, shieldOfFaithKey)
	if targets := got.GetTargets(); len(targets) != 1 || targets[0].GetCharacterId() != a.pens.GetId() {
		t.Errorf("the kept cast's targets = %v, want Pensantus, the second copy's", targets)
	}
	if n, m := a.effectRows(t, a.toren.GetId(), shieldOfFaithKey), a.effectRows(t, a.pens.GetId(), shieldOfFaithKey); n != 0 || m != 1 {
		t.Errorf("Shield of Faith effects: Toren %d, Pensantus %d; want 0 and 1", n, m)
	}
}

// A bestiary monster is like a creature: no cast is kept for it, whatever the master called it, and it is not a target of
// anybody else's.
func TestAMonsterLeavesNoCastAndIsNoTargetAfterTheCombat(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.monsterSetup(t, true)
	a.h.roller.queue(20)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = "monster:acolyte", 1, "Monge", new(false)
	})
	e = a.begin(t, a.get(t, a.master))
	a.mustCast(t, a.master, e, "Monge", blessKey, slotOfLevel(1), a.at(t, "Monge"), noCastRoll)
	e = a.passTo(t, e, "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Monge", "Toren"), noCastRoll)
	a.endCombat(t, e)
	for _, u := range []*user{a.master, a.ana} {
		got := a.oneActive(t, u, blessKey) // Brisa's alone
		if targets := got.GetTargets(); len(targets) != 1 || targets[0].GetCharacterId() != a.toren.GetId() {
			t.Errorf("%s reads the targets %v, want Toren alone", u.id, targets)
		}
	}
}

// shortRest has the table take a short rest.
func shortRest(t *testing.T, a *armed) {
	t.Helper()
	if _, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_SHORT, IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("TakeRest(short) error = %v", err)
	}
}

// brisaFalls has the master take Brisa to 0 hit points.
func brisaFalls(t *testing.T, a *armed) {
	t.Helper()
	a.correct(t, a.bri, hpIs(0))
}

// wantCastsHint blesses in a combat, ends it, has a player join, and checks who is told the casts changed by take.
func wantCastsHint(t *testing.T, audience string, lateHears bool, take func(*testing.T, *armed)) {
	t.Helper()
	a := blessedAndOut(t)
	late := a.h.newUser("Dani")
	a.h.join(a.master, a.campaignID, late)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE character_effects SET audience = $1`, audience); err != nil {
		t.Fatalf("set the audience: %v", err)
	}
	ws := []*watcher{a.master.watch(t, a.campaignID), a.ana.watch(t, a.campaignID), late.watch(t, a.campaignID)}
	for _, w := range ws {
		w.ready(t)
	}
	a.streamsHeard(t, ws...)
	take(t, a)
	for i, heard := range a.streamsHeard(t, ws...) {
		want := i < 2 || lateHears
		got := slices.ContainsFunc(heard, func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetSpellCastsChanged() != nil })
		if got != want {
			t.Errorf("%s: hinted %v, want %v", []string{"master", "Ana", "the late player"}[i], got, want)
		}
	}
}

// The end of a kept cast on a rest or at 0 hit points is told to who reads the cast and to who could read an effect that
// goes with it: a player who joined after the combat reads no cast, and hears of it only for an effect for everyone.
func TestTheHintOfAKeptCastOnARestAndAtZeroHitPoints(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		audience  string
		lateHears bool
		take      func(*testing.T, *armed)
	}{
		"a rest, effects for their owner": {"owner", false, shortRest},
		"a rest, effects for everyone":    {"all", true, shortRest},
		"0 hit points, for their owner":   {"owner", false, brisaFalls},
		"0 hit points, for everyone":      {"all", true, brisaFalls},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wantCastsHint(t, tc.audience, tc.lateHears, tc.take)
		})
	}
}
