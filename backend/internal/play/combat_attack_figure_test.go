package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The damage figure in force is rolled and kept (#1034). These tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	figureTwo      = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS
	figureHalf     = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_HALF_HIT_POINTS
	figureThrown   = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_THROWN
	batBite        = "monster:bat#bite"
	roperTendril   = "monster:roper#tendril"
	bugbearJavelin = "monster:bugbear#javelin"
)

// withFigure is a d20 with the master's choice of figure.
func withFigure(face int32, kind rulesv1.DamageFigureKind) func(*playv1.RollAttackRequest) {
	return func(r *playv1.RollAttackRequest) {
		d20(face)(r)
		r.Figure = &kind
	}
}

// keyOfLine is the key of the attack line with the key of the action or the name on the sheet.
func (a *armed) keyOfLine(t *testing.T, e *playv1.Encounter, who, action, name string) string {
	t.Helper()
	at := figureLine(a.mustOptions(t, a.master, e, who), action, name)
	if at == nil {
		t.Fatalf("no attack %s of %s", name, who)
	}
	return at.GetKey()
}

// The grip the master picks is kept by the roll that uses it, a miss too, and goes with a later reaction.
func TestFigure_TheGripIsKeptForTheLaterRolls(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:hobgoblin", false)
	key := a.keyOfLine(t, e, who, hobgoblinLongsword, "Espada longa")
	a.mustAttack(t, a.master, e, who, key, "Toren", withFigure(1, figureTwo))
	if got := figureLine(a.mustOptions(t, a.master, a.get(t, a.master), who), key, "").GetFigureInForce(); got.GetKind() != figureTwo {
		t.Fatalf("in force after a miss = %v, want the two hands", got)
	}
	e = a.passTo(t, a.get(t, a.master), "Toren")
	res, err := a.attackAs(t, a.master, e, who, key, "Toren", d20(20), true)
	if err != nil {
		t.Fatalf("RollAttack(as a reaction) error = %v", err)
	}
	if p := res.GetPendingDamage(); p.GetDiceSides() != 10 || p.GetFigure() != figureTwo {
		t.Errorf("the reaction's damage = d%d %v, want the d10 of two hands", p.GetDiceSides(), p.GetFigure())
	}
}

// A readied attack of the same grip rolls it too.
func TestFigure_AReadiedAttackRollsTheGrip(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:hobgoblin", false)
	key := a.keyOfLine(t, e, who, hobgoblinLongsword, "Espada longa")
	a.mustAttack(t, a.master, e, who, key, "Toren", withFigure(1, figureTwo))
	e = a.ownTurnAgain(t, a.get(t, a.master), who)
	a.mustReady(t, a.master, &playv1.ReadyActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, who), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: key, TargetCombatantId: a.id(t, "Toren"),
	})
	e = a.mustEndTurn(t, a.master, e)
	a.mustAnswer(t, a.master, e, a.mustFire(t, e, who).GetId(), useTyped(20))
	open := a.mustOptions(t, a.master, a.get(t, a.master), who).GetPendingDamages()
	if len(open) != 1 || open[0].GetDiceSides() != 10 || open[0].GetFigure() != figureTwo {
		t.Errorf("the readied damage = %v, want one of a d10", open)
	}
}

// A figure is the master's to choose, and one the attack has; the players read none.
func TestFigure_OnlyTheMasterAndOnlyOnesTheAttackHas(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:hobgoblin", false)
	key := a.keyOfLine(t, e, who, hobgoblinLongsword, "Espada longa")
	_, err := a.attack(t, a.master, e, who, key, "Toren", withFigure(20, rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_ENLARGED))
	wantCode(t, "an enlarged longsword", err, connect.CodeInvalidArgument)
	pending := a.mustAttack(t, a.master, e, who, key, "Toren", withFigure(20, figureTwo)).GetPendingDamage()
	if pending.GetFigure() != figureTwo {
		t.Fatalf("the master's damage = %v, want the two hands", pending)
	}
	for name, u := range map[string]*user{"Toren's player": a.caio, "another player": a.ana} {
		seen := protojson.Format(a.get(t, u))
		for _, line := range a.logEntries(t, u, e) {
			seen += protojson.Format(line)
		}
		if strings.Contains(seen, "DAMAGE_FIGURE") || strings.Contains(seen, "two_hands") {
			t.Errorf("%s reads the figure: %s", name, seen)
		}
	}
	a.land(t, e, pending.GetId())
	e = a.passTo(t, a.get(t, a.master), "Toren")
	_, err = a.attack(t, a.caio, e, "Toren", battleaxe, who, withFigure(10, figureTwo))
	wantCode(t, "a player's figure", err, connect.CodePermissionDenied)
}

// Each creature has its own choice.
func TestFigure_ACopyHasItsOwn(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 10, "Pensantus": 5, "Brisa": 1}, reveal: []string{"Goblin"}, setup: true, theatre: true,
	})
	res := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Hidden = "monster:hobgoblin", 2, new(false)
	})
	labels := map[string]string{}
	for _, c := range res.GetEncounter().GetCombatants() {
		labels[c.GetId()] = c.GetLabel()
	}
	one, other := labels[res.GetCombatantIds()[0]], labels[res.GetCombatantIds()[1]]
	e = a.passTo(t, a.begin(t, a.get(t, a.master)), one)
	key := a.keyOfLine(t, e, one, hobgoblinLongsword, "Espada longa")
	a.mustAttack(t, a.master, e, one, key, "Toren", withFigure(1, figureTwo))
	e = a.passTo(t, a.get(t, a.master), other)
	if got := figureLine(a.mustOptions(t, a.master, e, other), key, "").GetFigureInForce(); got.GetKind() != 0 {
		t.Errorf("the copy's grip = %v, want the first", got)
	}
}

// A swarm at half of its hit points rolls the other figure.
func TestFigure_ASwarmsHalfIsRolled(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:swarm-of-rats", false)
	e, err := a.adjustHP(t, e, who, damageHP(12))
	if err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	key := a.keyOfLine(t, e, who, swarmBites, "Mordidas")
	pending := a.hitFor(t, a.master, e, who, key, "Toren")
	if pending.GetDiceCount() != 1 || pending.GetFigure() != figureHalf {
		t.Errorf("a half swarm's damage = %v", pending)
	}
}

// On a map a javelin past its melee reach rolls the thrown figure, and the target list says so.
func TestFigure_AThrowPastTheReach(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, false, "monster:bugbear", false) // Toren two squares away
	key := a.keyOfLine(t, e, who, bugbearJavelin, "Azagaia")
	marked := func() bool {
		t.Helper()
		for _, l := range a.mustOptions(t, a.master, a.get(t, a.master), who).GetAttackTargets() {
			for _, target := range l.GetTargets() {
				if l.GetAttackKey() == key && target.GetCombatantId() == a.id(t, "Toren") {
					return target.GetThrownFigure()
				}
			}
		}
		t.Fatal("Toren is not a target of the javelin")
		return false
	}
	if !marked() {
		t.Error("10 ft away is not marked as thrown")
	}
	pending := a.hitFor(t, a.master, e, who, key, "Toren")
	if pending.GetDiceCount() != 1 || pending.GetFigure() != figureThrown {
		t.Errorf("the thrown javelin = %v", pending)
	}
}

// A spear kept in two hands and thrown past its melee reach rolls the one-hand dice, and the options say the same.
func TestFigure_AGripIsThrownWithOneHand(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, false, "monster:guard", false) // Toren two squares away
	key := a.keyOfLine(t, e, who, "monster:guard#spear", "Lança")
	a.mustAttack(t, a.master, e, who, key, "Toren", withFigure(1, figureTwo))
	e = a.ownTurnAgain(t, a.get(t, a.master), who)
	opts := a.mustOptions(t, a.master, e, who)
	line := figureLine(opts, key, "")
	if line.GetFigureInForce().GetKind() != figureTwo || line.GetAppFigure().GetKind() != figureThrown {
		t.Fatalf("the spear = %v, want two hands kept and a throw of its own", line)
	}
	marked := false
	for _, l := range opts.GetAttackTargets() {
		for _, target := range l.GetTargets() {
			marked = marked || l.GetAttackKey() == key && target.GetCombatantId() == a.id(t, "Toren") && target.GetThrownFigure()
		}
	}
	if !marked {
		t.Error("Toren 10 ft away is not marked as a throw")
	}
	pending := a.hitFor(t, a.master, e, who, key, "Toren")
	want := line.GetAppFigure().GetDamageDice()
	if pending.GetDiceCount() != want.GetCount() || pending.GetDiceSides() != want.GetSides() || pending.GetBonus() != want.GetBonus() {
		t.Errorf("the thrown spear = %v, want %v", pending, want)
	}
}

// A flat damage asks no die, and a critical hit doubles nothing of it.
func TestFigure_AFlatBiteIsNotDoubled(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:bat", false)
	pending := a.mustAttack(t, a.master, e, who, batBite, "Toren", d20(20)).GetPendingDamage()
	if pending.GetDiceCount() != 0 || pending.GetBonus() != 1 || pending.GetCriticalMax() != 0 {
		t.Fatalf("the critical bite = %v, want 1 flat", pending)
	}
	got := a.mustDamage(t, a.master, e, pending.GetId(), inAppDamage).GetPendingDamage()
	if got.GetAmount() != 1 {
		t.Errorf("amount = %d, want 1", got.GetAmount())
	}
}

// An attack with no damage opens none; the grapple comes on the hit.
func TestFigure_NoDamageOffersTheGrappleOnTheHit(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:roper", false)
	res := a.mustAttack(t, a.master, e, who, roperTendril, "Toren", d20(20))
	if res.GetPendingDamage() != nil {
		t.Errorf("a tendril opened %v", res.GetPendingDamage())
	}
	offers := ridersOfKind(a.get(t, a.master), playv1.HitRiderKind_HIT_RIDER_KIND_CREATURE)
	if len(offers) != 1 || offers[0].GetActionKey() != roperTendril {
		t.Errorf("the offers = %v, want the tendril's", offers)
	}
}

// A flat damage with typed dice asks none of them: a critical hit lands the number.
func TestFigure_AFlatBiteWithTypedDice(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:bat", false)
	pending := a.mustAttack(t, a.master, e, who, batBite, "Toren", d20(20)).GetPendingDamage()
	if got := a.mustDamage(t, a.master, e, pending.GetId(), typedDamage(0)).GetPendingDamage(); got.GetAmount() != 1 {
		t.Errorf("amount = %d, want 1", got.GetAmount())
	}
}

// The grip goes with an opportunity attack made on an offer.
func TestFigure_AnOpportunityAttackRollsTheGrip(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:hobgoblin", false)
	key := a.keyOfLine(t, e, who, hobgoblinLongsword, "Espada longa")
	e = a.passTo(t, a.get(t, a.master), "Toren")
	offer := a.mustOffer(t, e, "Toren", who).GetOpportunityOfferId()
	res, err := a.attackAs(t, a.master, e, who, key, "Toren", func(r *playv1.RollAttackRequest) {
		withFigure(20, figureTwo)(r)
		r.OpportunityOfferId = offer
	}, true)
	if err != nil {
		t.Fatalf("RollAttack(on the offer) error = %v", err)
	}
	if p := res.GetPendingDamage(); p.GetDiceSides() != 10 || p.GetFigure() != figureTwo {
		t.Errorf("the damage = %v, want the d10 of two hands", p)
	}
}

// With no map and nothing said the javelin is taken from beside: it rolls its melee dice.
func TestFigure_AThrowWithNoMapRollsTheMeleeDice(t *testing.T) {
	t.Parallel()
	a, e, who := creatureFight(t, true, "monster:bugbear", false)
	key := a.keyOfLine(t, e, who, bugbearJavelin, "Azagaia")
	pending := a.hitFor(t, a.master, e, who, key, "Toren")
	if pending.GetDiceCount() != 2 || pending.GetFigure() != rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_UNSPECIFIED {
		t.Errorf("the javelin = %v, want its 2d6", pending)
	}
}
