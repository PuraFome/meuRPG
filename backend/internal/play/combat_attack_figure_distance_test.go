package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Without a map the thrown figure follows the distance (#1034, RN-25): the melee dice beside, the thrown
// ones from any other distance. These tests need the database (MEURPG_TEST_DATABASE_URL).

// bugbearFight is the bugbear's turn without a map, with the key of its javelin (2d6 beside, 1d6 thrown).
func bugbearFight(t *testing.T) (*armed, *playv1.Encounter, string, string) {
	t.Helper()
	a, e, who := creatureFight(t, true, "monster:bugbear", false)
	key := a.keyOfLine(t, e, who, bugbearJavelin, "Azagaia")
	return a, e, who, key
}

// wantJavelin checks the damage opened is the one of the dice said, with the kind of its figure.
func wantJavelin(t *testing.T, what string, p *playv1.PendingDamage, thrown bool) {
	t.Helper()
	count, kind := int32(2), rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_UNSPECIFIED
	if thrown {
		count, kind = 1, figureThrown
	}
	if p.GetDiceCount() != count || p.GetDiceSides() != 6 || p.GetFigure() != kind {
		t.Errorf("%s: the javelin = %dd%d %v, want %dd6 %v", what, p.GetDiceCount(), p.GetDiceSides(), p.GetFigure(), count, kind)
	}
}

func TestFigure_AThrowWithNoMapIsMarkedByDistance(t *testing.T) {
	t.Parallel()
	a, _, who, key := bugbearFight(t)
	toren := targetOf(a.mustOptions(t, a.master, a.get(t, a.master), who), key, "Toren")
	if toren.GetThrownFigure() {
		t.Error("the distance taken when nothing is said is beside: not a throw")
	}
	want := map[playv1.AttackDistance]bool{farBeside: false, farInReach: true, farLong: true, farBeyond: true}
	if len(toren.GetAtDistance()) != len(want) {
		t.Fatalf("at_distance = %v, want %d entries", toren.GetAtDistance(), len(want))
	}
	for _, at := range toren.GetAtDistance() {
		if got := at.GetThrownFigure(); got != want[at.GetDistance()] {
			t.Errorf("%v: thrown_figure = %v, want %v", at.GetDistance(), got, want[at.GetDistance()])
		}
	}
}

func TestFigure_AThrowWithNoMapRollsByDistance(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		roll   func(*playv1.RollAttackRequest)
		thrown bool
	}{
		"beside":   {roll: far(farBeside, d20(19))},
		"in reach": {roll: far(farInReach, d20(19)), thrown: true},
		"long":     {roll: far(farLong, twoD20(19)), thrown: true},
		"beyond": {roll: far(farBeyond, func(r *playv1.RollAttackRequest) {
			twoD20(19)(r)
			r.ConfirmedRules = []playv1.MasterRule{ruleReach}
		}), thrown: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, who, key := bugbearFight(t)
			wantJavelin(t, name, a.mustAttack(t, a.master, e, who, key, "Toren", tc.roll).GetPendingDamage(), tc.thrown)
		})
	}
}

// The undo of a throw leaves the combat as it was.
func TestUndoFigure_AThrowWithNoMap(t *testing.T) {
	t.Parallel()
	a, e, who, key := bugbearFight(t)
	newUndoWatch(t, a).run(t, "a javelin thrown without a map", nil, func() {
		wantJavelin(t, "thrown", a.mustAttack(t, a.master, e, who, key, "Toren", far(farInReach, d20(19))).GetPendingDamage(), true)
	})
}

// A readied attack says its distance when it is fired.
func TestFigure_AReadiedThrowWithNoMap(t *testing.T) {
	t.Parallel()
	a, e, who, key := bugbearFight(t)
	a.mustReady(t, a.master, &playv1.ReadyActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, who), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: key, TargetCombatantId: a.id(t, "Toren"),
	})
	e = a.mustEndTurn(t, a.master, e)
	a.mustAnswer(t, a.master, e, a.mustFire(t, e, who).GetId(), func(r *playv1.AnswerReactionRequest) {
		useTyped(19)(r)
		r.Distance = farInReach
	})
	open := a.mustOptions(t, a.master, a.get(t, a.master), who).GetPendingDamages()
	if len(open) != 1 {
		t.Fatalf("the readied damage = %v, want one", open)
	}
	wantJavelin(t, "readied", open[0], true)
}

// An opportunity attack is a melee one.
func TestFigure_AnOpportunityAttackWithNoMapRollsTheMeleeDice(t *testing.T) {
	t.Parallel()
	a, e, who, key := bugbearFight(t)
	e = a.passTo(t, e, "Toren")
	offer := a.mustOffer(t, e, "Toren", who).GetOpportunityOfferId()
	res, err := a.attackAs(t, a.master, e, who, key, "Toren", func(r *playv1.RollAttackRequest) {
		d20(19)(r)
		r.OpportunityOfferId = offer
	}, true)
	if err != nil {
		t.Fatalf("RollAttack(on the offer) error = %v", err)
	}
	wantJavelin(t, "opportunity", res.GetPendingDamage(), false)
}

// A roll held for a bard's Cutting Words keeps the distance it was taken at.
func TestFigure_AHeldThrowWithNoMap(t *testing.T) {
	t.Parallel()
	party := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.bri = a.bia.heroWith(t, a.campaignID, "Brisa", classLevel("class:bard", 3, "subclass:lore"), abilities(10, 14, 12, 10, 16), []string{rapier}, nil, nil)
	})
	a, e, who := creatureFightOf(t, party, true, "monster:bugbear", false)
	key := a.keyOfLine(t, e, who, bugbearJavelin, "Azagaia")
	held := a.mustAttack(t, a.master, e, who, key, "Toren", far(farInReach, d20(19)))
	if !held.GetRoll().GetHeldForReaction() {
		t.Fatalf("the attack = %v, want it held for the bard", held)
	}
	window := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if window == nil {
		t.Fatal("the bard has no Cutting Words window")
	}
	a.mustAnswer(t, a.bia, e, window.GetId(), func(r *playv1.AnswerReactionRequest) {
		r.Answer = playv1.ReactionChoice_REACTION_CHOICE_PASS
	})
	open := a.mustOptions(t, a.master, a.get(t, a.master), who).GetPendingDamages()
	if len(open) != 1 {
		t.Fatalf("the replayed damage = %v, want one", open)
	}
	wantJavelin(t, "held", open[0], true)
}
