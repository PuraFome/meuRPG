package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The undo of a feature's answer against the areas spells keep on the map, and what each player hears of it (#869).
// The features are invented. These tests need the database (MEURPG_TEST_DATABASE_URL).

// areaFightOf is a Ragna whose race has the effect, and a Pensantus who prepared Grease.
func areaFightOf(t *testing.T, effect func() []*rulesv1.TableEffect) (*armed, string) {
	t.Helper()
	var race string
	a := newArmedWith(t, func(a *armed) {
		race = riderRace(t, a, effect()...)
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", race, 5, abilities(16, 13, 14, 10, 10), []string{greataxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:human", 1, abilities(10, 14, 12, 16, 10),
			nil, []string{fireBolt}, []string{greaseKey}, []string{greaseKey})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
		a.goblin = a.master.npc(t, a.campaignID, "Goblin", 60, 12)
	})
	return a, race
}

// greaseAt has Pensantus, on turn, cast Grease at the point and end the turn; the area has the square.
func (a *armed) greaseAt(t *testing.T, e *playv1.Encounter, col, row int32) {
	t.Helper()
	(&cave{armed: a}).mustCastArea(t, a.ana, "Pensantus", greaseKey, slotOfLevel(1), at(col, row), nil)
	if zs := a.get(t, a.master).GetZones(); len(zs) != 1 || !zoneHas(zs[0], col, row) {
		t.Fatalf("zones = %v, want the grease over (%d, %d)", zs, col, row)
	}
	a.mustEndTurn(t, a.ana, e)
}

// wantUndoRefused checks that the master has nothing to undo and that asking changes nothing.
func (a *armed) wantUndoRefused(t *testing.T, e *playv1.Encounter, w *undoWatch) {
	t.Helper()
	id := a.log(t, a.master, e).GetUndoableEventId()
	if id != "" {
		t.Errorf("the log offers an undo of %s, want none", id)
	} else {
		id = newKey()
	}
	before := w.picture(t)
	wantBlockedBy(t, "UndoLastAction", a.undo(t, a.master, e, id), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO)
	if diff := difference(before, w.picture(t)); len(diff) != 0 {
		t.Errorf("the refused undo changed the combat by %v", diff)
	}
}

// goblinArea is Ragna's push of the Goblin from (4, 3) to (6, 3), with Grease cast at the point.
func goblinArea(t *testing.T, col, row int32) (a *armed, e *playv1.Encounter, w *undoWatch, before []string) {
	t.Helper()
	a, _ = areaFightOf(t, func() []*rulesv1.TableEffect {
		return []*rulesv1.TableEffect{moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)}
	})
	p := sturdyPlan(a, 4)
	p.players = map[string]int32{"Pensantus": 20, "Ragna": 18, "Brisa": 1}
	e = a.start(t, p)
	a.greaseAt(t, e, col, row)
	w = newUndoWatch(t, a)
	a.hitFoe(t, e, "Goblin")
	before = w.picture(t)
	a.h.roller.queue(20) // the Goblin's save against the grease, when the push takes it there
	a.answerFeature(t, e, featurePush, nil)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{6, 3} {
		t.Fatalf("the Goblin stands at %v, want (6, 3)", got)
	}
	return a, e, w, before
}

// A push into an area that catches at once is one undo with what the area did.
func TestUndoOfAPushIntoAnArea(t *testing.T) {
	t.Parallel()
	a, e, w, before := goblinArea(t, 6, 3)
	a.mustUndo(t, e)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("the Goblin stands at %v, want (4, 3)", got)
	}
	a.oneFeatureOffer(t, a.caio)
	if diff := difference(before, w.picture(t)); len(diff) != 0 {
		t.Errorf("after the undo the combat differs from before the answer by %v", diff)
	}
}

// A push that ends beside the area is one undo: the creature is back and the offer is open again.
func TestAPushBesideAnAreaIsUndone(t *testing.T) {
	t.Parallel()
	a, e, _, _ := goblinArea(t, 6, 6)
	a.mustUndo(t, e)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("the Goblin stands at %v, want (4, 3)", got)
	}
	a.oneFeatureOffer(t, a.caio)
}

// A push into an area that asks a player's character for the save is undone with the question, pending or answered.
func TestUndoOfAPushIntoAnAreaThatAsksTheSave(t *testing.T) {
	t.Parallel()
	for name, answered := range map[string]bool{"the save pending": false, "the save answered": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := npcGreaseFight(t)
			a.wantCaughtBack(t, "a push into Grease", func() {
				a.answerAsMaster(t, e)
				window := a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
				if window == nil {
					t.Fatal("Ragna's player is not asked the save")
				}
				if answered {
					if _, err := a.rollEffectSave(t, a.caio, a.get(t, a.caio), window.GetId(), effectSaveFace(20)); err != nil {
						t.Fatalf("RollEffectSave() error = %v", err)
					}
				}
			})
			a.oneFeatureOffer(t, a.master) // Orla's offer is the master's
		})
	}
}

// npcGreaseFight is Orla hitting Ragna beside a Grease that Pensantus cast two squares behind Ragna.
func npcGreaseFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, race := areaFightOf(t, func() []*rulesv1.TableEffect {
		return []*rulesv1.TableEffect{moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)}
	})
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Orla",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: abilities(16, 13, 14, 10, 10), RaceKey: race, Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}},
			WeaponKeys: []string{greataxe}, FeatureChoiceKeys: styleOf("class:fighter", 5, nil),
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Orla) error = %v", err)
	}
	orla := made.Msg.GetCharacter().GetId()
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: orla}},
		npcRolls: []int{15},
		players:  map[string]int32{"Pensantus": 20, "Ragna": 5, "Brisa": 1}, // d20 faces
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Orla": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	a.greaseAt(t, e, 1, 3)
	pd := a.hitFor(t, a.master, e, "Orla", greataxe, "Ragna")
	a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(2))
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	return a, e
}

// answerAsMaster has the master push with the only feature offer.
func (a *armed) answerAsMaster(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.useFeature(t, a.master, e, a.oneFeatureOffer(t, a.master).GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
}

// vampirePush is Ragna's hit on a vampire, which has Legendary Resistance, beside a Pensantus who goes first.
func vampirePush(t *testing.T, effect func() []*rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a, _ := areaFightOf(t, effect)
	p := sturdyPlan(a, 8)
	p.setup, p.at = true, nil
	p.players = map[string]int32{"Pensantus": 20, "Ragna": 18, "Brisa": 1} // d20 faces
	e := a.start(t, p)
	a.h.roller.queue(1) // the vampire's initiative, after the players'
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = vampireKey, 1, "Vampiro", new(false)
	})
	a.begin(t, a.get(t, a.master))
	a.put(t, "Ragna", 3, 3)
	a.put(t, "Vampiro", 4, 3)
	a.put(t, "Goblin", 3, 8)
	e = a.get(t, a.master)
	return a, e
}

// spikedFight is a Ragna whose race has the move and who carries the weapon, hitting the Goblin at the column beside
// the Spike Growth of a Pensantus who went first. The spikes' 20 ft reach the columns 5 to 13 of the Goblin's row.
func spikedFight(t *testing.T, move *rulesv1.TableEffect, weapon string, goblinCol int32) (*cave, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		race := riderRace(t, a, move)
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", race, 5, abilities(16, 13, 14, 10, 10), []string{greataxe, shortbowKey}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:druid", "race:human", 3, abilities(10, 14, 12, 10, 16),
			nil, nil, nil, []string{spikeGrowthKey})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
		a.goblin = a.master.npc(t, a.campaignID, "Goblin", 60, 12)
	})
	p := sturdyPlan(a, goblinCol)
	p.players = map[string]int32{"Pensantus": 20, "Ragna": 18, "Brisa": 1}
	e := a.start(t, p)
	c := &cave{armed: a}
	c.mustCastArea(t, a.ana, "Pensantus", spikeGrowthKey, slotOfLevel(2), at(9, 3), nil)
	a.mustEndTurn(t, a.ana, e)
	pd := a.hitFor(t, a.caio, e, "Ragna", weapon, "Goblin")
	a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(1))
	return c, e
}

// A push or a pull through Spike Growth, which hurts for each square crossed and asks no save, is undone as a walk is:
// the creature, the damage that waits, its line and the answer go together.
func TestAPushThroughSpikeGrowthIsUndoneWithItsDamage(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		move, weapon string
		col          int32
		choice       playv1.HitRiderChoice
	}{
		"push": {rules.ForcedMovePush, greataxe, 4, featurePush},
		"pull": {rules.ForcedMovePull, shortbowKey, 8, featurePull},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := spikedFight(t, moveEffect(tc.move, 10, rules.ExtraDamageEachHit), tc.weapon, tc.col)
			w := newUndoWatch(t, c.armed)
			w.run(t, "the answer", nil, func() {
				c.answerFeature(t, e, tc.choice, nil)
				if got := c.pendingDiceOf(t, "Goblin", spikeGrowthKey); len(got) != 1 {
					t.Fatalf("damages of the spikes = %v, want one: the positive control", got)
				}
			})
			if got := c.pendingDiceOf(t, "Goblin", spikeGrowthKey); len(got) != 0 {
				t.Errorf("damages of the spikes = %v after the undo, want none", got)
			}
		})
	}
}

// A damage of the spikes that was rolled is undone first; the answer after it.
func TestARolledSpikeDamageIsUndoneBeforeThePush(t *testing.T) {
	t.Parallel()
	c, e := spikedFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit), greataxe, 4)
	c.answerFeature(t, e, featurePush, nil)
	ids := c.rowsOf(t, `SELECT id::text FROM pending_damages WHERE attack_key = $1 AND status = 'awaiting_roll'`, spikeGrowthKey)
	if len(ids) != 1 {
		t.Fatalf("damages of the spikes = %v, want one", ids)
	}
	c.mustDamage(t, c.master, e, ids[0], inAppDamage)
	c.mustUndo(t, e) // the damage's roll
	if got := c.pendingDiceOf(t, "Goblin", spikeGrowthKey); len(got) != 1 {
		t.Fatalf("damages of the spikes = %v, want it waiting again", got)
	}
	c.mustUndo(t, e) // the answer
	if got := c.pendingDiceOf(t, "Goblin", spikeGrowthKey); len(got) != 0 {
		t.Errorf("damages of the spikes = %v after the answer's undo, want none", got)
	}
	if got := c.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("the Goblin stands at %v, want (4, 3)", got)
	}
	c.oneFeatureOffer(t, c.caio)
}

// A push of a creature whose own area goes with it (Spirit Guardians) is not undone, even when the area catches nobody.
func TestAPushThatTakesACreaturesOwnAreaAlongIsNotUndone(t *testing.T) {
	t.Parallel()
	var race string
	a := newArmedWith(t, func(a *armed) {
		race = riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
		a.toren = a.caio.caster(t, a.campaignID, "Ragna", "class:cleric", "race:human", 5, abilities(14, 12, 14, 10, 16),
			[]string{maceKey}, []string{sacredFlame}, nil, []string{spiritGuardiansKey})
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 10), nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Orla",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: abilities(16, 13, 14, 10, 10), RaceKey: race, Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}},
			WeaponKeys: []string{"equipment:javelin"}, FeatureChoiceKeys: styleOf("class:fighter", 5, nil),
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Orla) error = %v", err)
	}
	// Orla throws from 30 ft, outside the 15 ft of the guardians.
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}},
		npcRolls: []int{15},
		players:  map[string]int32{"Ragna": 20, "Pensantus": 5, "Brisa": 1}, // d20 faces
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Orla": {9, 3}, "Pensantus": {10, 8}, "Brisa": {8, 8}},
	})
	(&cave{armed: a}).mustCastArea(t, a.caio, "Ragna", spiritGuardiansKey, slotOfLevel(3), at(3, 3), nil)
	a.mustEndTurn(t, a.caio, e)
	pd := a.hitFor(t, a.master, e, "Orla", "equipment:javelin", "Ragna")
	a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(2))
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	a.keepAllConcentrations(t, e)
	w := newUndoWatch(t, a)
	a.answerAsMaster(t, e)
	if got := a.squareOfLabel(t, "Ragna"); got != [2]int32{1, 3} {
		t.Fatalf("Ragna stands at %v, want (1, 3)", got)
	}
	if zs := a.get(t, a.master).GetZones(); len(zs) != 1 || !zoneHas(zs[0], 1, 3) || zoneHas(zs[0], 6, 3) {
		t.Fatalf("zones = %v, want the guardians around (1, 3)", zs)
	}
	a.wantUndoRefused(t, e, w)
}

// noSightOf is a sight under which one user sees no square.
type noSightOf struct {
	squareHidden
	blind string
}

func (s noSightOf) Sees(u string, _ grid.Square) bool { return u != s.blind }

// On a map with fog, a player who sees nothing hears of the undo of an answer only the content-free hints of any change:
// the combat with no revision, and the log.
func TestTheUndoOfAnAnswerOnAFogMapTellsABlindPlayerNothing(t *testing.T) {
	t.Parallel()
	a, e := npcFeatureHit(t)
	a.h.svc.fog = fogOf{FogSource: &dragFogRecorder{}, sight: noSightOf{squareHidden: squareHidden{users: []string{a.caio.id, a.ana.id, a.bia.id}}, blind: a.bia.id}}
	a.answerAsMaster(t, e)
	a.h.hints.Settle(t)
	blind, master := a.bia.watch(t, a.campaignID), a.master.watch(t, a.campaignID)
	blind.ready(t)
	master.ready(t)
	a.mustUndo(t, e)
	both := a.streamsHeard(t, blind, master)
	heard := both[0]
	for _, ev := range heard {
		changed, log := ev.GetEncounterChanged(), ev.GetCombatLogChanged()
		if (changed == nil || changed.GetRevision() != 0) && (log == nil || log.GetFull()) {
			t.Errorf("the blind player heard %v", ev)
		}
	}
	if len(heard) == 0 {
		t.Error("the blind player heard nothing: the positive control")
	}
	if !slices.ContainsFunc(both[1], func(ev *playv1.WatchGameSessionResponse) bool {
		return ev.GetEncounterChanged().GetRevision() != 0
	}) {
		t.Error("the master heard no revision: the positive control")
	}
}

// A creature with Legendary Resistance that a push takes into an area asks the master, and the push is undone with
// the question.
func TestUndoOfAPushIntoAnAreaThatAsksTheMaster(t *testing.T) {
	t.Parallel()
	a, e := vampirePush(t, func() []*rulesv1.TableEffect {
		return []*rulesv1.TableEffect{moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)}
	})
	a.put(t, "Pensantus", 6, 8)
	a.greaseAt(t, e, 6, 3)
	w := newUndoWatch(t, a)
	a.hitFoe(t, e, "Vampiro")
	before := w.picture(t)
	a.answerFeature(t, e, featurePush, nil)
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatal("the master is not asked the vampire's save")
	}
	a.mustUndo(t, e)
	if diff := difference(before, w.picture(t)); len(diff) != 0 {
		t.Errorf("after the undo the combat differs from before the answer by %v", diff)
	}
}

// An answer held for Legendary Resistance is undone, with the use given back; the hit under it is not.
func TestUndoOfAnAnswerHeldForLegendaryResistance(t *testing.T) {
	t.Parallel()
	a, e := vampirePush(t, func() []*rulesv1.TableEffect { return []*rulesv1.TableEffect{saveEffect()} })
	a.mustEndTurn(t, a.ana, e)
	a.hitFoe(t, e, "Vampiro")
	a.h.roller.queue(1)
	a.answerFeature(t, e, featurePush, nil)
	window := a.windowOf(t, a.master, resistKind)
	if window == nil {
		t.Fatal("the answer is not held for the master")
	}
	if _, err := a.resistUse(t, a.master, e, window, "Vampiro"); err != nil {
		t.Fatalf("AnswerReaction() error = %v", err)
	}
	if got := a.resistSpentBy(t, "Vampiro"); got != 1 {
		t.Fatalf("the vampire spent %d uses, want 1", got)
	}
	a.mustUndo(t, e)
	if got := a.resistSpentBy(t, "Vampiro"); got != 0 {
		t.Errorf("after the undo the vampire spent %d uses, want 0", got)
	}
	a.oneFeatureOffer(t, a.caio)
	if id := a.log(t, a.master, e).GetUndoableEventId(); id != "" {
		t.Errorf("the log offers an undo of %s under the held answer, want none", id)
	}
}

// The undo of an answer is told to whoever was told of the answer: an unseen attacker's push moved a token on the
// players' screens, so they are told to read the combat again, as with a seen one, and nothing else of the attacker.
func TestTheUndoOfAnAnswerIsToldAsTheAnswerWas(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		hidden         bool
		changed, lines int // the hints of the combat and of its log the player hears
	}{
		"a seen attacker":    {changed: 1, lines: 1},
		"an unseen attacker": {hidden: true, changed: 1}, // the answer's line was never the players'
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var before func(a *armed, e *playv1.Encounter)
			if tc.hidden {
				before = hideOrla(t)
			}
			a, e := npcFeatureHitAfter(t, before)
			a.answerAsMaster(t, e)
			a.h.hints.Settle(t)
			stream := a.caio.watch(t, a.campaignID)
			stream.ready(t)
			a.mustUndo(t, e)
			wantCombatHints(t, a.streamHeard(t, stream), tc.changed, tc.lines)
		})
	}
}

// hideOrla is the master hiding Orla.
func hideOrla(t *testing.T) func(a *armed, e *playv1.Encounter) {
	t.Helper()
	return func(a *armed, e *playv1.Encounter) {
		t.Helper()
		if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Orla"), IdempotencyKey: newKey(), Hidden: true,
		})); err != nil {
			t.Fatalf("SetCombatantHidden() error = %v", err)
		}
	}
}

// wantCombatHints checks how many hints of the combat and of its log a stream heard.
func wantCombatHints(t *testing.T, heard []*playv1.WatchGameSessionResponse, changed, lines int) {
	t.Helper()
	var gotChanged, gotLines int
	for _, ev := range heard {
		switch {
		case ev.GetEncounterChanged() != nil:
			gotChanged++
		case ev.GetCombatLogChanged() != nil:
			gotLines++
		}
	}
	if got, want := []int{gotChanged, gotLines}, []int{changed, lines}; !slices.Equal(got, want) {
		t.Errorf("the player heard %v of the combat and its log, want %v: %v", got, want, heard)
	}
}
