package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Who reads what of a feature's effect on an immune target, when it ends, and what it gives at once (#869). The
// features are invented. These tests need the database (MEURPG_TEST_DATABASE_URL).

// orlaFight is Orla, an NPC with the race's effects, hitting Ragna, whose race has the same ones; the offer is open.
func orlaFight(t *testing.T, effects ...*rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a, race := areaFightOf(t, func() []*rulesv1.TableEffect { return effects })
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
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}},
		npcRolls: []int{15},
		players:  map[string]int32{"Pensantus": 20, "Ragna": 5, "Brisa": 1}, // d20 faces
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Orla": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	a.mustEndTurn(t, a.ana, e)
	pd := a.hitFor(t, a.master, e, "Orla", greataxe, "Ragna")
	a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(2))
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	return a, e
}

func (a *armed) applyAsMaster(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.useFeature(t, a.master, e, a.oneFeatureOffer(t, a.master).GetId(), featureApply, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
}

// The target's own player reads the truth of their character, as the master does; every other player reads what they
// read of a target the effect holds, whatever its visibility.
func TestAnImmuneCharacterReadsTheTruthOfItself(t *testing.T) {
	t.Parallel()
	immunity := &rulesv1.TableEffect{Type: "condition_immunity", Conditions: []string{proneCond}}
	for name, visibility := range map[string]rulesv1.TableEffectAudience{
		"public": rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC,
		"owner":  rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_OWNER,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := orlaFight(t, immunity, proneOnHit(rules.ExtraDamageEachHit, func(x *rulesv1.TableEffect) { x.HitEffect.Visibility = visibility }))
			a.applyAsMaster(t, e)
			for who, u := range map[string]*user{"the master": a.master, "Ragna's player": a.caio} {
				ragna := byLabel(t, a.get(t, u), "Ragna")
				if slices.Contains(ragna.GetConditions(), proneCond) || len(ragna.GetConditionNamesPt()) != 0 {
					t.Errorf("%s reads %v on an immune Ragna", who, ragna.GetConditions())
				}
			}
			a.wantOthersReadCondition(t, visibility == rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC)
		})
	}
}

// wantOthersReadCondition checks what the other players read of Ragna: the condition when the effect is public, and no card.
func (a *armed) wantOthersReadCondition(t *testing.T, public bool) {
	t.Helper()
	for who, u := range map[string]*user{"Pensantus's player": a.ana, "Brisa's player": a.bia} {
		ragna := byLabel(t, a.get(t, u), "Ragna")
		if got := slices.Contains(ragna.GetConditions(), proneCond); got != public {
			t.Errorf("%s reads prone = %v, want %v", who, got, public)
		}
		if len(ragna.GetEffects()) != 0 {
			t.Errorf("%s reads the cards %v", who, ragna.GetEffects())
		}
	}
}

// The clock is anchored to the attacker: when it leaves the fight, the effect leaves with it.
func TestAFeaturesEffectGoesWithItsAttacker(t *testing.T) {
	t.Parallel()
	a, e := orlaFight(t, proneOnHit(rules.ExtraDamageEachHit))
	a.applyAsMaster(t, e)
	if got := a.featureRows(t); len(got) != 1 {
		t.Fatalf("effects = %v, want one", got)
	}
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Orla"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	if got := a.featureRows(t); len(got) != 0 {
		t.Errorf("effects = %v, want none", got)
	}
}

// An offer answered on another's turn (a reaction's attack) counts from the attacker's next turn.
func TestAFeaturesEffectAnsweredOnAnothersTurn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lasts string
		held  bool // at Ragna's turn of round 2
	}{
		"start of the next turn": {rules.HitLastsStartOfHolderTurn, false},
		"end of the next turn":   {rules.HitLastsEndOfHolderTurn, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit, func(x *rulesv1.TableEffect) { x.Lasts = tc.lasts }))
			a.passTo(t, e, "Goblin")
			res, err := a.attackAs(t, a.master, e, "Ragna", greataxe, "Goblin", d20(19), true)
			if err != nil {
				t.Fatalf("RollAttack() as a reaction error = %v", err)
			}
			a.mustDamage(t, a.master, e, res.GetPendingDamage().GetId(), typedDamage(2))
			a.answerFeature(t, e, featureApply, nil)
			a.endTurnsUntil(t, "Ragna", 2)
			if got := len(a.featureRows(t)) == 1; got != tc.held {
				t.Errorf("at Ragna's turn: held = %v, want %v", got, tc.held)
			}
			a.endTurnsUntil(t, "Pensantus", 2)
			if got := a.featureRows(t); len(got) != 0 {
				t.Errorf("after Ragna's turn: effects = %v, want none", got)
			}
		})
	}
}

// A failed save that waits for Legendary Resistance lands the effect once when the master lets it stand, and not at all
// when the trait is used.
func TestAFeaturesEffectHeldForLegendaryResistance(t *testing.T) {
	t.Parallel()
	for name, used := range map[string]bool{"the trait used": true, "the failure stands": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := sturdyFight(t, proneOnHit(rules.ExtraDamageEachHit, riderSave))
			p := sturdyPlan(a, 8)
			p.setup, p.at = true, nil
			e := a.start(t, p)
			a.h.roller.queue(1)
			a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
				r.CreatureKey, r.Count, r.Name, r.Hidden = adultRedDragon, 1, "Draco", new(false)
			})
			a.begin(t, a.get(t, a.master))
			a.put(t, "Ragna", 3, 3)
			a.put(t, "Draco", 4, 3)
			a.put(t, "Goblin", 3, 8)
			e = a.get(t, a.master)
			pd := a.mustAttack(t, a.caio, e, "Ragna", greataxe, "Draco", d20(20)).GetPendingDamage()
			a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(2))
			a.h.roller.queue(1, 1, 1)
			a.answerFeature(t, e, featureApply, nil)
			window := a.windowOf(t, a.master, resistKind)
			if window == nil {
				t.Fatal("the answer is not held for the master")
			}
			var labels []string
			want := 1
			if used {
				labels, want = []string{"Draco"}, 0
			}
			if _, err := a.resistUse(t, a.master, e, window, labels...); err != nil {
				t.Fatalf("AnswerReaction() error = %v", err)
			}
			if got := a.featureRows(t); len(got) != want {
				t.Errorf("effects = %v, want %d", got, want)
			}
		})
	}
}

// The temporary hit points an effect gives are not added by a second answer, and the undo of an answer takes back what
// it gave.
func TestAFeaturesEffectTemporaryHitPointsAreUndone(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit, func(x *rulesv1.TableEffect) {
		x.HitEffect = &rulesv1.TableSpellEffect{Modifiers: []*rulesv1.TableEffectModifier{{
			Kind: rulesv1.TableEffectModifierKind_TABLE_EFFECT_MODIFIER_KIND_TEMP_HP, Value: 5,
		}}}
	}))
	temp := func() int32 {
		_, got, _ := a.hp(t, "Goblin")
		return got
	}
	a.hitFoe(t, e, "Goblin")
	w := newUndoWatch(t, a)
	w.run(t, "the first answer", nil, func() {
		a.answerFeature(t, e, featureApply, nil)
		if got := temp(); got != 5 {
			t.Fatalf("temporary hit points = %d, want 5", got)
		}
	})
	a.answerFeature(t, e, featureApply, nil)
	a.ragnaAttacksAgain(t)
	a.hitFoe(t, e, "Goblin")
	before := temp()
	w.run(t, "the second answer", nil, func() {
		a.answerFeature(t, e, featureApply, nil)
		if got := temp(); got != 5 {
			t.Errorf("temporary hit points = %d after a second answer, want 5", got)
		}
	})
	if got := temp(); got != before {
		t.Errorf("temporary hit points = %d after the undo, want %d", got, before)
	}
}

// except_source spares the attacker and no one else.
func TestAFeaturesDisadvantageSparesTheAttackerAlone(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit, func(x *rulesv1.TableEffect) {
		x.HitEffect = &rulesv1.TableSpellEffect{Modifiers: []*rulesv1.TableEffectModifier{{
			Kind: rulesv1.TableEffectModifierKind_TABLE_EFFECT_MODIFIER_KIND_ATTACK_DISADVANTAGE, ExceptSource: true,
		}}}
	}))
	a.hitFoe(t, e, "Goblin")
	a.answerFeature(t, e, featureApply, nil)
	a.passTo(t, e, "Goblin")
	opts := a.mustOptions(t, a.master, e, "Goblin")
	const bow = "basic:1"
	for label, want := range map[string]bool{"Ragna": false, "Pensantus": true} {
		tg := targetOf(opts, bow, label)
		if tg == nil {
			t.Fatalf("the Goblin's bow does not list %s", label)
		}
		if got := strings.Contains(sourceTextsOf(tg.GetSources()), "Investida da Mesa"); got != want {
			t.Errorf("against %s: sources %q, want the feature's = %v", label, sourceTextsOf(tg.GetSources()), want)
		}
	}
}
