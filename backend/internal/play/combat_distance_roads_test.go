package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The roads an attack roll takes, and the damage of its hit.

// wantSpellResult checks every result of the cast on the target.
func (a *armed) wantSpellResult(t *testing.T, res *playv1.CastSpellResponse, label string, want playv1.RollMode, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	id := a.id(t, label)
	found := false
	for _, tg := range res.GetCast().GetTargets() {
		if tg.GetCombatantId() != id {
			continue
		}
		found = true
		got := []playv1.AdvantageSourceKind{}
		for _, s := range tg.GetAttackSources() {
			got = append(got, s.GetKind())
		}
		if tg.GetAttackMode() != want || !slices.Equal(got, append([]playv1.AdvantageSourceKind{}, kinds...)) {
			t.Errorf("the ray on %s: mode %v, sources %v; want %v, %v", label, tg.GetAttackMode(), got, want, kinds)
		}
	}
	if !found {
		t.Errorf("the cast has no result on %s", label)
	}
}

func TestDistance_ACastWithRaysAtTwoDistances(t *testing.T) {
	t.Parallel()
	a := newDistanceParty(t)
	e := a.theatreCasters(t, 1)
	for _, l := range []string{"Goblin", "Capitão Goblin"} {
		a.setConditions(t, e, l, proneHeld...)
	}
	res := a.mustCast(t, a.master, e, "Pensantus", scorchingRay, slotOfLevel(2), []*playv1.SpellTarget{
		{CombatantId: a.id(t, "Goblin"), Darts: 2, Distance: farBeside},
		{CombatantId: a.id(t, "Capitão Goblin"), Darts: 1, Distance: farInReach},
	}, castInApp)
	a.wantSpellResult(t, res, "Goblin", rolledAdvantage, sourceProne)
	a.wantSpellResult(t, res, "Capitão Goblin", rolledDisadvantage, sourceProne)
	a.wantBeside(t, "after the cast", map[string][]string{"Pensantus": {"Goblin"}, "Capitão Goblin": {}})
}

// wantLoggedMode reads the mode of the newest attack from the d20 of its log
// line, rolled with 8 and 9.
func (a *armed) wantLoggedMode(t *testing.T, e *playv1.Encounter, want playv1.RollMode) {
	t.Helper()
	for _, r := range a.log(t, a.master, e).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() != playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK {
				continue
			}
			roll := en.GetAttackRoll()
			if got := modeOfEightAndNine(roll); got != want {
				t.Errorf("the attack rolled %v (%v), want %v", got, roll, want)
			}
			return
		}
	}
	t.Error("no attack in the log")
}

// modeOfEightAndNine is the mode a roll of 8 and 9 had: two d20 say it was not normal, and the one kept which.
func modeOfEightAndNine(roll *playv1.DiceRoll) playv1.RollMode {
	switch {
	case len(roll.GetFaces()) != 2:
		return rolledNormal
	case roll.GetTotal()-roll.GetModifier() == 9:
		return rolledAdvantage
	}
	return rolledDisadvantage
}

// useFar is "Usar" on a readied attack with the app's dice and the distance said.
func useFar(d playv1.AttackDistance) func(*playv1.AnswerReactionRequest) {
	return func(r *playv1.AnswerReactionRequest) {
		r.Answer = playv1.ReactionChoice_REACTION_CHOICE_USE
		r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
		r.Distance = d
	}
}

func TestDistance_AReadiedAttackIsAnsweredWithADistance(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	req := a.readyAttack(t, e)
	req.ActionKey = longbowKey
	a.mustReady(t, a.caio, req)
	a.mustEndTurn(t, a.master, e)
	w := a.mustFire(t, e, "Toren")
	a.h.roller.queue(8, 9)
	a.mustAnswer(t, a.caio, e, w.GetId(), useFar(farLong))
	a.wantLoggedMode(t, e, rolledDisadvantage)
}

func TestDistance_AnAnswerThatReleasesNoAttackTakesNone(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	a.mustReady(t, a.caio, a.readyAttack(t, e))
	a.mustEndTurn(t, a.master, e)
	w := a.mustFire(t, e, "Toren")
	_, err := a.answerReaction(t, a.caio, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		passAnswer(r)
		r.Distance = farBeside
	})
	wantCode(t, "a pass with a distance", err, connect.CodeInvalidArgument)
}

func TestDistance_AReadiedSpellSaysItOnEachTarget(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	a.setConditions(t, e, "Goblin", proneHeld...)
	a.passTo(t, e, "Pensantus")
	a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", scorchingRay, 2, "Goblin"))
	a.mustEndTurn(t, a.master, e)
	w := a.mustFire(t, e, "Pensantus")
	res := a.mustAnswer(t, a.master, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		useSpellAnswer(r)
		r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
		r.Targets = []*playv1.SpellTarget{{CombatantId: a.id(t, "Goblin"), Darts: 3, Distance: farBeside}}
	})
	if !res.GetResult().GetUsed() {
		t.Fatalf("the use's result = %v", res.GetResult())
	}
	a.wantBeside(t, "after the release", map[string][]string{"Pensantus": {"Goblin"}})
}

// The dragon's tail reaches past 5 ft, so its legendary attack says a distance.
func TestDistance_ALegendaryAttack(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		distance playv1.AttackDistance
		mode     playv1.RollMode
	}{
		"beside":   {distance: farBeside, mode: rolledAdvantage},
		"in reach": {distance: farInReach, mode: rolledDisadvantage},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := onToren(t)
			a.setConditions(t, e, "Toren", proneOnly...)
			a.h.roller.queue(8, 9)
			res, err := a.attack(t, a.master, e, "Draco", dragonTail, "Toren", func(r *playv1.RollAttackRequest) {
				inAppRoll(r)
				r.LegendaryOption, r.Distance = "tail-attack", tc.distance
			})
			if err != nil {
				t.Fatalf("the legendary attack: %v", err)
			}
			wantKinds(t, "the roll", res.GetRoll().GetMode(), res.GetRoll(), tc.mode, false, sourceProne)
		})
	}
}

// The mode asked of the master is compared with the suggestion from the distance.
func TestDistance_ARequestedModeIsComparedFromTheDistance(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	res, err := a.caio.combat.RequestRollMode(t.Context(), connect.NewRequest(&playv1.RequestRollModeRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), AttackerId: a.id(t, "Toren"), AttackKey: longbowKey, TargetId: a.id(t, "Goblin"),
		RollMode: rolledNormal, Reason: "o vento parou", IdempotencyKey: newKey(), Distance: farLong,
	}))
	if err != nil {
		t.Fatalf("RequestRollMode() from long range error = %v", err)
	}
	if res.Msg.GetRequest().GetId() == "" {
		t.Error("no request kept")
	}
}

// newDistanceLucky is a party with a halfling who shoots a bow.
func newDistanceLucky(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:halfling", 2,
			abilities(16, 14, 14, 10, 8), []string{longbowKey}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 2, abilities(16, 14, 14, 10, 8), []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(16, 14, 14, 10, 8), []string{battleaxe}, nil)
	})
	e := a.theatreThree(t)
	return a, e
}

// A roll held for a question keeps its distance through the answer.
func TestDistance_AHeldRollKeepsItsDistance(t *testing.T) {
	t.Parallel()
	a, e := newDistanceLucky(t)
	a.h.roller.queue(1, 12)
	held := a.mustAttack(t, a.caio, e, "Toren", longbowKey, "Goblin", far(farLong, inAppRoll))
	if held.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("the roll of a 1 = %v, want it held for Lucky", held.GetRoll())
	}
	res, err := a.answerLucky(t, a.caio, e, held.GetHeldRollOffer().GetHoldId(), rerollTyped(15))
	if err != nil {
		t.Fatalf("AnswerLucky() error = %v", err)
	}
	roll := res.GetAttack().GetRoll()
	wantKinds(t, "the roll after the answer", roll.GetMode(), roll, rolledDisadvantage, false, sourceLong)
}

// The thrown back missile asks nothing: it is in reach.
func TestDistance_AThrowBackIsInReach(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = monkThree(t, a)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3, abilities(10, 16, 14, 16, 8), []string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Reator": 10, "Brisa": 1}, reveal: []string{"Goblin"}, theatre: true,
	})
	e = a.passTo(t, e, "Goblin")
	hit := a.mustAttack(t, a.master, e, "Goblin", shortBow, "Reator", d20(19))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(1))
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES)
	a.mustAnswer(t, a.ana, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		r.Answer, r.Roll = playv1.ReactionChoice_REACTION_CHOICE_USE, &playv1.AnswerReactionRequest_Typed{Typed: 10}
	})
	a.setConditions(t, e, "Goblin", proneHeld...)
	a.h.roller.queue(8, 9)
	thrown, err := a.throwBack(t, a.ana, e, w.GetId(), "Reator", "Goblin", inAppRoll)
	if err != nil {
		t.Fatalf("RollAttack(throw back) error = %v", err)
	}
	wantKinds(t, "the throw back", thrown.GetRoll().GetMode(), thrown.GetRoll(), rolledDisadvantage, false, sourceProne)
}

// ragingThrower is a raging barbarian with a handaxe in a combat without a map.
func ragingThrower(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		scores := &rulesv1.AbilityScores{Strength: 16, Dexterity: 12, Constitution: 14, Intelligence: 8, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:barbarian", "race:human", 3, scores, []string{handaxeKey}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 2, scores, []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{battleaxe}, nil)
	})
	e := a.theatreThree(t)
	e, err := a.action(t, a.caio, e, "Toren", "feature:rage")
	if err != nil {
		t.Fatalf("TakeAction(Rage) error = %v", err)
	}
	return a, e
}

// hasRageLine says the damage has Rage's line.
func hasRageLine(p *playv1.PendingDamage) bool {
	for _, part := range p.GetParts() {
		if part.GetKey() == combat.AutoRage {
			return true
		}
	}
	return false
}

// The hit of a weapon thrown in reach is a ranged attack, so Rage adds nothing,
// also when the damage is rolled in a later call; from beside it adds.
func TestDistance_TheDamageFollowsTheChoice(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		distance playv1.AttackDistance
		rage     bool
	}{
		"nothing said": {rage: true},
		"beside":       {distance: farBeside, rage: true},
		"thrown":       {distance: farInReach},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := ragingThrower(t)
			hit := a.mustAttack(t, a.caio, e, "Toren", handaxeKey, "Goblin", far(tc.distance, d20(19))).GetPendingDamage()
			if hit == nil {
				t.Fatal("the hit opened no damage")
			}
			if got := hasRageLine(hit); got != tc.rage {
				t.Errorf("the rage's line at the attack = %v, want %v", got, tc.rage)
			}
			rolled := a.mustDamage(t, a.caio, e, hit.GetId(), inAppDamage).GetPendingDamage()
			if got := hasRageLine(rolled); got != tc.rage {
				t.Errorf("the rage's line after the damage roll = %v, want %v", got, tc.rage)
			}
		})
	}
}
