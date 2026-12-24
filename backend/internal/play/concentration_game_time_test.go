package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Game time that moves outside a combat takes the time of a live concentration with it (SRD 5.1, "Duration"). These
// tests need the database.

// ritualFinished has Pensantus cast Alarm as a ritual (11 minutes) and the master finish it: game time moves on.
func (a *armed) ritualFinished(t *testing.T) {
	t.Helper()
	cast := a.mustCastOut(t, a.ana, a.pens, alarmKey, nil, true, nil).GetCast()
	if _, err := a.finish(t, a.master, cast.GetId()); err != nil {
		t.Fatalf("ConfirmCastTimePassed() error = %v", err)
	}
}

// wantCastOver checks the cast ended with the concentration and left nothing on Toren.
func (a *armed) wantCastOver(t *testing.T, id string) {
	t.Helper()
	c := a.castByID(t, a.master, id)
	if c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED || c.GetEndReason() != playv1.OutsideCastEnd_OUTSIDE_CAST_END_CONCENTRATION {
		t.Errorf("the cast = %v, want ended with the concentration", c)
	}
	if n := a.effectRows(t, a.toren.GetId(), blessKey); n != 0 {
		t.Errorf("Toren has %d Bless effects, want none", n)
	}
}

func (a *armed) wantFreeInNextCombat(t *testing.T) {
	t.Helper()
	a.closeFight(t)
	if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != "" {
		t.Errorf("in the next combat Brisa concentrates on %q, want nothing", got)
	}
}

func TestGameTimeOutsideEndsAConcentrationThatRanOut(t *testing.T) {
	t.Parallel()
	casts := map[string]func(t *testing.T, a *armed) string{
		"left by a combat": func(t *testing.T, a *armed) string {
			t.Helper()
			e := a.passTo(t, a.closeFight(t), "Brisa")
			a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
			a.endCombat(t, e)
			return a.oneActive(t, a.master, blessKey).GetId()
		},
		"made outside": func(t *testing.T, a *armed) string {
			t.Helper()
			return a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
		},
	}
	moves := map[string]func(t *testing.T, a *armed){
		"the master's time": func(t *testing.T, a *armed) {
			t.Helper()
			a.advanceGameTime(t, 600)
		},
		"a long casting's time": func(t *testing.T, a *armed) {
			t.Helper()
			a.ritualFinished(t)
		},
	}
	for cName, cast := range casts {
		for mName, move := range moves {
			t.Run(cName+", "+mName, func(t *testing.T) {
				t.Parallel()
				a := newCastingParty(t)
				id := cast(t, a)
				move(t, a)
				a.wantCastOver(t, id)
				res := a.adjustVitals(t, a.bri, hpIs(a.vitals(t, a.bri).GetHitPointsCurrent()-3))
				if res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != "" {
					t.Errorf("hit points lost: DC %d on cast %q, want none", res.GetConcentrationDc(), res.GetConcentrationCastId())
				}
				a.wantFreeInNextCombat(t)
			})
		}
	}
}

func TestGameTimeOutsideTakesAConcentrationInParts(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
	for _, left := range []int32{36, 12} {
		a.advanceGameTime(t, 24)
		if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != left {
			t.Errorf("Bless has %d seconds left, want %d", got, left)
		}
	}
	a.advanceGameTime(t, 12)
	a.wantCastOver(t, id)
}

func TestARestShorterThanTheSpellTakesItsTimeFromTheConcentration(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
	a.execSQL(t, `UPDATE spell_casts SET duration_seconds = 5400 WHERE id = $1`, id)
	rest := func() {
		t.Helper()
		if _, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_SHORT, IdempotencyKey: newKey()})); err != nil {
			t.Fatalf("TakeRest(short) error = %v", err)
		}
	}
	rest()
	if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != 1800 {
		t.Errorf("Bless has %d seconds left after a short rest, want 1800", got)
	}
	rest()
	if c := a.castByID(t, a.master, id); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED {
		t.Errorf("Bless after the rest that covers it = %v, want ended", c)
	}
}

func TestGameTimeOutsideLeavesAConcentrationWithNoTime(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
	a.execSQL(t, `UPDATE spell_casts SET duration_seconds = NULL WHERE id = $1`, id)
	a.advanceGameTime(t, 3600)
	if got := a.oneActive(t, a.master, blessKey); got.GetDurationSeconds() != 0 {
		t.Errorf("the spell with no time has %d seconds, want none", got.GetDurationSeconds())
	}
}

// A combat still being set up counts no rounds: game time moves the concentration its combatants carry.
func TestGameTimeInACombatSetupEndsTheCarriedConcentration(t *testing.T) {
	t.Parallel()
	moves := map[string]func(t *testing.T, a *armed){
		"the master's time": func(t *testing.T, a *armed) {
			t.Helper()
			a.advanceGameTime(t, 600)
		},
		"a long rest": func(t *testing.T, a *armed) {
			t.Helper()
			if err := a.rpcLongRest(t); err != nil {
				t.Fatalf("TakeRest(long) error = %v", err)
			}
		},
	}
	for name, move := range moves {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCastingParty(t)
			id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
			a.start(t, plan{
				npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
				players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, setup: true,
			})
			move(t, a)
			if c := a.castByID(t, a.master, id); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED {
				t.Errorf("the cast = %v, want ended", c)
			}
			if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != "" {
				t.Errorf("Brisa concentrates on %q in the combat, want nothing", got)
			}
		})
	}
}

// keptWolves casts Conjure Animals in a combat and ends it: the two wolves stay with the caster.
func keptWolves(t *testing.T) *armed {
	t.Helper()
	a := newBarkSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
	}
	a.endCombat(t, e)
	if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 2 {
		t.Fatalf("after the combat Sálvia has %d creatures, want the 2 wolves", n)
	}
	return a
}

// advanceFor is an AdvanceGameTime of an hour with one key, which the hint rig repeats.
func (a *armed) advanceFor(t *testing.T) (call, other func() error) {
	t.Helper()
	key := newKey()
	advance := func(seconds int32) func() error {
		return func() error {
			_, err := a.master.lasting.AdvanceGameTime(t.Context(), connect.NewRequest(&playv1.AdvanceGameTimeRequest{CampaignId: a.campaignID, IdempotencyKey: key, Seconds: seconds}))
			return err
		}
	}
	return advance(3600), advance(3601)
}

func TestGameTimeOutsideDismissesTheSummonAndTellsItsOwner(t *testing.T) {
	t.Parallel()
	for name, repeat := range map[string]func(g *hintRig, call, other func() error){
		"the same key again": func(g *hintRig, call, other func() error) {
			first := g.first(call, true)
			if !slices.Contains(first["Bia"], kCreaturesChanged) {
				g.t.Errorf("the owner heard %v, want creatures_changed", first["Bia"])
			}
			g.replay(call, first)
			g.refused(other)
		},
		"every send lost": func(g *hintRig, call, _ func() error) { g.lost(call) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := keptWolves(t)
			g := newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Caio": a.caio, "Ana": a.ana, "Bia": a.bia})
			call, other := a.advanceFor(t)
			repeat(g, call, other)
			if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 0 {
				t.Errorf("Sálvia still has %d creatures, want none", n)
			}
			if all := a.activeCasts(t, a.master); len(all) != 0 {
				t.Errorf("running casts = %v, want none", all)
			}
		})
	}
}

// A cast no combat carries asks nothing about the open session: ending it with none open works.
func TestArmorEndsMageArmorWithNoSessionOpen(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.ana, a.pens, mageArmorKey, slotOfLevel(1), false, []*charactersv1.Character{a.pens}).GetCast().GetId()
	open, err := a.h.svc.queries.GetOpenGameSession(t.Context(), a.campaignID)
	if err != nil {
		t.Fatalf("GetOpenGameSession() error = %v", err)
	}
	if _, err := a.master.play.EndGameSession(t.Context(), connect.NewRequest(&playv1.EndGameSessionRequest{CampaignId: a.campaignID, GameSessionId: open.ID})); err != nil {
		t.Fatalf("EndGameSession() error = %v", err)
	}
	got, err := a.master.characters.GetCharacter(t.Context(), connect.NewRequest(&charactersv1.GetCharacterRequest{CampaignId: a.campaignID, CharacterId: a.pens.GetId()}))
	if err != nil {
		t.Fatalf("GetCharacter() error = %v", err)
	}
	now := got.Msg.GetCharacter()
	now.GetSheet().GetFull().ArmorKey = leatherArmorKey
	if _, err := a.master.characters.UpdateCharacter(t.Context(), connect.NewRequest(&charactersv1.UpdateCharacterRequest{
		CampaignId: a.campaignID, CharacterId: now.GetId(), Revision: now.GetRevision(), Name: now.GetName(), Sheet: now.GetSheet(),
	})); err != nil {
		t.Fatalf("UpdateCharacter(armor on) error = %v", err)
	}
	var status string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT status FROM spell_casts WHERE id = $1`, id).Scan(&status); err != nil || status != castEnded {
		t.Errorf("Mage Armor = %q (err %v), want ended", status, err)
	}
}

// Time that passes while a combat is set up is not given back when that combat ends.
func TestGameTimeInACombatSetupStaysPassed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		seconds, want int32
		move          func(t *testing.T, a *armed)
	}{
		"the master's time": {60, 36, func(t *testing.T, a *armed) {
			t.Helper()
			a.advanceGameTime(t, 24)
		}},
		"a short rest": {5400, 1800, func(t *testing.T, a *armed) {
			t.Helper()
			if _, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_SHORT, IdempotencyKey: newKey()})); err != nil {
				t.Fatalf("TakeRest(short) error = %v", err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCastingParty(t)
			id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
			a.execSQL(t, `UPDATE spell_casts SET duration_seconds = $2 WHERE id = $1`, id, tc.seconds)
			a.execSQL(t, `UPDATE character_effects SET seconds_left = $2 WHERE character_id = $1`, a.toren.GetId(), tc.seconds)
			e := a.start(t, plan{
				npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
				players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, setup: true,
			})
			tc.move(t, a)
			a.endCombat(t, a.begin(t, e))
			if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got > tc.want || got <= 0 {
				t.Errorf("Bless has %d seconds left after the combat, want at most %d", got, tc.want)
			}
		})
	}
}

func TestGameTimeInACombatSetupTakesTheSummonOutOfTheCombat(t *testing.T) {
	t.Parallel()
	a := keptWolves(t)
	a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{2, 3, 4},
		players: map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12}, setup: true,
	})
	a.advanceGameTime(t, 3600)
	if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 0 {
		t.Errorf("Sálvia still has %d creatures, want none", n)
	}
	e := a.get(t, a.master)
	for _, c := range e.GetCombatants() {
		if strings.HasPrefix(c.GetLabel(), "Lobo") {
			t.Errorf("%s is still in the combat", c.GetLabel())
		}
	}
	if got := byLabel(t, e, "Sálvia").GetConcentrationSpell(); got != "" {
		t.Errorf("Sálvia concentrates on %q in the combat, want nothing", got)
	}
}

// The creatures that leave a combat in setup are told to who saw them, and the repeat of the key tells the same players.
func TestTheHintOfASummonLeavingACombatInSetupIsTheSameOnTheRepeat(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		hidden string // who is marked hidden, as a condition on combatants
		told   bool
	}{
		"all in sight":      {told: true},
		"the caster hidden": {hidden: `label = 'Sálvia'`, told: true},
		"all hidden":        {hidden: `kind = 'creature' OR label = 'Sálvia'`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := keptWolves(t)
			a.start(t, plan{
				npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{2, 3, 4},
				players: map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12}, setup: true,
			})
			if tc.hidden != "" {
				a.execSQL(t, `UPDATE combatants SET hidden = true WHERE `+tc.hidden)
			}
			a.wantSameOnTheRepeat(t, tc.told)
		})
	}
}

// wantSameOnTheRepeat moves game time and repeats its key, and checks each time that the three players are all told the
// combat changed, or none of them.
func (a *armed) wantSameOnTheRepeat(t *testing.T, told bool) {
	t.Helper()
	g := newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Caio": a.caio, "Ana": a.ana, "Bia": a.bia})
	call, _ := a.advanceFor(t)
	first := g.first(call, true)
	replay := g.replay(call, first)
	for when, heard := range map[string]map[string][]string{"first call": first, "repeat": replay} {
		for _, who := range []string{"Caio", "Ana", "Bia"} {
			if got := slices.Contains(heard[who], kEncounter); got != told {
				t.Errorf("%s heard encounter_changed in the %s = %v, want %v (heard %v)", who, when, got, told, heard[who])
			}
		}
	}
}

// The hint of a combat in setup goes to who reads it, the same on the repeat of the key.
func TestTheHintOfACombatInSetupGoesToWhoReadsIt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		revealed, onToren bool
		sql               string // what else holds of the effect
		caio, ana         bool
	}{
		"nothing of it seen":  {},
		"the caster seen":     {revealed: true, caio: true, ana: true},
		"the one it holds on": {onToren: true, caio: true},
		"its owner's alone":   {onToren: true, sql: `UPDATE combatant_states SET audience = 'owner'`, caio: true},
		"its owner's alone, with an outward condition": {onToren: true, caio: true, sql: `WITH held AS (UPDATE combatant_states SET audience = 'owner', condition_keys = '{condition:paralyzed}' RETURNING combatant_id)
			UPDATE combatants SET conditions = '{condition:paralyzed}', effect_conditions = '{condition:paralyzed}' WHERE id IN (SELECT combatant_id FROM held)`},
		"the master's, with a bonus to the rolls":    {onToren: true, sql: `UPDATE combatant_states SET player_visible = false`, caio: true},
		"the master's, with nothing its owner reads": {onToren: true, sql: `UPDATE combatant_states SET player_visible = false, modifiers = '[]'`},
		"the master's, with an outward condition": {onToren: true, caio: true, sql: `WITH held AS (UPDATE combatant_states SET player_visible = false, condition_keys = '{condition:paralyzed}' RETURNING combatant_id)
			UPDATE combatants SET conditions = '{condition:paralyzed}', effect_conditions = '{condition:paralyzed}' WHERE id IN (SELECT combatant_id FROM held)`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wantSetupHint(t, tc.revealed, tc.onToren, tc.sql, tc.caio, tc.ana)
		})
	}
}

// A combat in setup on a map with the fog of war: the NPC that concentrates is in the dark, seen by Pensantus's player alone.
func TestTheHintOfACombatInSetupInTheDarkGoesToWhoSeesTheCreature(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	res, err := f.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: f.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Orla",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 10}, RaceKey: "race:human",
			Classes: []*charactersv1.ClassLevel{classLevel("class:cleric", 3, "subclass:life")}, PreparedSpellKeys: []string{blessKey},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(NPC) error = %v", err)
	}
	orla := res.Msg.GetCharacter()
	f.mustCastOut(t, f.master, orla, blessKey, slotOfLevel(1), false, []*charactersv1.Character{orla})
	f.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: orla.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, setup: true, reveal: []string{"Orla"},
		at: map[string][2]int32{"Toren": {6, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}, "Orla": {16, 7}},
	})
	g := newHintRig(t, f.h, f.campaignID, f.master, map[string]*user{"Caio": f.caio, "Ana": f.ana, "Bia": f.bia})
	call, _ := f.advanceFor(t)
	first := g.first(call, true)
	for when, heard := range map[string]map[string][]string{"first call": first, "repeat": g.replay(call, first)} {
		for who, want := range map[string]bool{"master": true, "Ana": true, "Caio": false, "Bia": false} {
			if got := slices.Contains(heard[who], kEncounter); got != want {
				t.Errorf("%s heard encounter_changed in the %s = %v, want %v (heard %v)", who, when, got, want, heard[who])
			}
		}
	}
}

// wantSetupHint ends by game time the concentration of a hidden or revealed NPC in a combat in setup, on itself or on Toren.
func wantSetupHint(t *testing.T, revealed, onToren bool, sql string, caio, ana bool) {
	t.Helper()
	a := newCastingParty(t)
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Orla",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 10}, RaceKey: "race:human",
			Classes: []*charactersv1.ClassLevel{classLevel("class:cleric", 3, "subclass:life")}, PreparedSpellKeys: []string{blessKey},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(NPC) error = %v", err)
	}
	orla := res.Msg.GetCharacter()
	target := orla
	if onToren {
		target = a.toren
	}
	a.mustCastOut(t, a.master, orla, blessKey, slotOfLevel(1), false, []*charactersv1.Character{target})
	p := plan{
		npcs: []*playv1.Participant{{CharacterId: orla.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, setup: true,
	}
	if revealed {
		p.reveal = []string{"Orla"}
	}
	a.start(t, p)
	if sql != "" {
		a.execSQL(t, sql)
	}
	g := newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Caio": a.caio, "Ana": a.ana})
	call, _ := a.advanceFor(t)
	first := g.first(call, true)
	replay := g.replay(call, first)
	for who, want := range map[string]bool{"master": true, "Ana": ana, "Caio": caio} {
		for when, heard := range map[string]map[string][]string{"first call": first, "repeat": replay} {
			if got := slices.Contains(heard[who], kEncounter); got != want {
				t.Errorf("%s heard encounter_changed in the %s = %v, want %v (heard %v)", who, when, got, want, heard[who])
			}
		}
	}
}
