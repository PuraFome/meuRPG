package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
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
func goblinArea(t *testing.T, col, row int32) (*armed, *playv1.Encounter, *undoWatch) {
	t.Helper()
	a, _ := areaFightOf(t, func() []*rulesv1.TableEffect {
		return []*rulesv1.TableEffect{moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)}
	})
	p := sturdyPlan(a, 4)
	p.players = map[string]int32{"Pensantus": 20, "Ragna": 18, "Brisa": 1}
	e := a.start(t, p)
	a.greaseAt(t, e, col, row)
	w := newUndoWatch(t, a)
	a.hitFoe(t, e, "Goblin")
	a.h.roller.queue(20) // the Goblin's save against the grease, when the push takes it there
	a.answerFeature(t, e, featurePush, nil)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{6, 3} {
		t.Fatalf("the Goblin stands at %v, want (6, 3)", got)
	}
	return a, e, w
}

// A push into an area that catches at once is not undone.
func TestAPushIntoAnAreaIsNotUndone(t *testing.T) {
	t.Parallel()
	a, e, w := goblinArea(t, 6, 3)
	a.wantUndoRefused(t, e, w)
}

// A push that ends beside the area is one undo: the creature is back and the offer is open again.
func TestAPushBesideAnAreaIsUndone(t *testing.T) {
	t.Parallel()
	a, e, _ := goblinArea(t, 6, 6)
	a.mustUndo(t, e)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("the Goblin stands at %v, want (4, 3)", got)
	}
	a.oneFeatureOffer(t, a.caio)
}

// A push into an area that asks a player's character for the save is not undone, pending or answered.
func TestAPushIntoAnAreaThatAsksTheSaveIsNotUndone(t *testing.T) {
	t.Parallel()
	for name, answered := range map[string]bool{"the save pending": false, "the save answered": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := npcGreaseFight(t)
			w := newUndoWatch(t, a)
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
			a.wantUndoRefused(t, e, w)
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

// A creature with Legendary Resistance that a push takes into an area asks the master, and the push is not undone.
func TestAPushIntoAnAreaThatAsksTheMasterIsNotUndone(t *testing.T) {
	t.Parallel()
	a, e := vampirePush(t, func() []*rulesv1.TableEffect {
		return []*rulesv1.TableEffect{moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)}
	})
	a.put(t, "Pensantus", 6, 8)
	a.greaseAt(t, e, 6, 3)
	w := newUndoWatch(t, a)
	a.hitFoe(t, e, "Vampiro")
	a.answerFeature(t, e, featurePush, nil)
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatal("the master is not asked the vampire's save")
	}
	a.wantUndoRefused(t, e, w)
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
	for name, hidden := range map[string]bool{"a seen attacker": false, "an unseen attacker": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := npcFeatureHitAfter(t, func(a *armed, e *playv1.Encounter) {
				if !hidden {
					return
				}
				if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
					CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Orla"), IdempotencyKey: newKey(), Hidden: true,
				})); err != nil {
					t.Fatalf("SetCombatantHidden() error = %v", err)
				}
			})
			a.answerAsMaster(t, e)
			a.h.hints.Settle(t)
			stream := a.caio.watch(t, a.campaignID)
			stream.ready(t)
			a.mustUndo(t, e)
			var changed, lines int
			heard := a.streamHeard(t, stream)
			for _, ev := range heard {
				switch {
				case ev.GetEncounterChanged() != nil:
					changed++
				case ev.GetCombatLogChanged() != nil:
					lines++
				}
			}
			want := []int{1, 1}
			if hidden {
				want[1] = 0 // the answer's line was never the players'
			}
			if got := []int{changed, lines}; !slices.Equal(got, want) {
				t.Errorf("the player heard %v of the combat and its log, want %v: %v", got, want, heard)
			}
		})
	}
}
