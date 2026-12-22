package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A common attack whose roll waits for a question, when its target falls, leaves the combat or is dismissed (RN-31): the attack
// cannot be made, so the question ends, the Inspiration it spent comes back once, and the roller may attack another creature in the
// same turn or end it. A creature that is only hidden keeps the question.

// askRoll is what makes an attack's roll wait: the d20s are two, the Inspiration's advantage.
type askRoll struct {
	name   string
	die    bool
	d20s   []int
	answer func(*playv1.AnswerHeldRollRequest)
}

var askRolls = []askRoll{
	{"Lucky", false, []int{1, 1}, luckyAnswer(2)},
	{"a Bardic die", true, []int{2, 3}, dieAnswer(false)},
}

// prepare grants the Inspiration to the character of the label, gives it the die when the roll asks about one, and scripts the d20s.
func (f *favorFight) prepare(t *testing.T, label string, c *charactersv1.Character, k askRoll) {
	t.Helper()
	if k.die {
		f.giveCombatantDie(t, label, f.e)
	}
	f.give(t, c)
	f.h.roller.queue(k.d20s...)
}

// askAttack has Toren attack the target with the Inspiration and returns the question that waits with it spent.
func (f *favorFight) askAttack(t *testing.T, target string, k askRoll) string {
	t.Helper()
	f.prepare(t, "Toren", f.toren, k)
	res, err := f.attack(t, f.caio, f.e, "Toren", battleaxe, target, func(r *playv1.RollAttackRequest) { inAppRoll(r); r.SpendFavor = true })
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" || f.favorHolds(t) {
		t.Fatalf("Toren's attack on %s = %v, %v (Inspiration there %v); want the question with the Inspiration spent", target, res, err, f.favorHolds(t))
	}
	return id
}

// wantAttacksAnother has Toren attack the other creature in the same turn; a die he still holds is asked about, and kept.
func (f *favorFight) wantAttacksAnother(t *testing.T, target, ended string) {
	t.Helper()
	res, err := f.attack(t, f.caio, f.e, "Toren", battleaxe, target, d20(2))
	if err != nil {
		t.Errorf("Toren's attack on %s error = %v, want it accepted: the first attack was not made", target, err)
		return
	}
	id := res.GetHeldRollOffer().GetHoldId()
	if id == ended {
		t.Errorf("the attack on %s answers with the question %s that ended", target, id)
	}
	if id != "" {
		if _, err := f.answerHeldRoll(t, f.caio, id, dieAnswer(false)); err != nil {
			t.Errorf("the answer of the second attack error = %v", err)
		}
	}
}

// newTargetFight is the halfling party with Toren first and two enemies next to him.
func newTargetFight(t *testing.T) *favorFight {
	t.Helper()
	a := newCastersOf(t, 3, "race:halfling")
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}},
		npcRolls: []int{3, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin", "Capitão Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Capitão Goblin": {3, 4}, "Pensantus": {10, 3}, "Brisa": {4, 9}},
	})
	return favorFightOf(t, a, e)
}

// lostTarget takes the Goblin out of the fight by another change.
type lostTarget struct {
	name string
	lose func(t *testing.T, f *favorFight)
}

var lostTargets = []lostTarget{
	{"the target falls", func(t *testing.T, f *favorFight) {
		t.Helper()
		if _, err := f.adjustHP(t, f.e, "Goblin", damageHP(100)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints(Goblin) error = %v", err)
		}
	}},
	{"the target is removed", func(t *testing.T, f *favorFight) {
		t.Helper()
		if _, err := f.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
			CampaignId: f.campaignID, EncounterId: f.e.GetId(), CombatantId: f.id(t, "Goblin"), IdempotencyKey: newKey(),
		})); err != nil {
			t.Fatalf("RemoveCombatant(Goblin) error = %v", err)
		}
	}},
}

// afterTheLoss is what the player does with the turn once the question ended.
type afterTheLoss struct {
	name string
	do   func(t *testing.T, f *favorFight, ended string)
}

var turnGoesOn = []afterTheLoss{
	{"another creature is attacked", func(t *testing.T, f *favorFight, ended string) {
		t.Helper()
		f.wantAttacksAnother(t, "Capitão Goblin", ended)
	}},
	{"the player ends the turn", func(t *testing.T, f *favorFight, _ string) {
		t.Helper()
		if err := f.endTurnOfToren(t, f.caio, newKey()); err != nil {
			t.Errorf("Toren's EndTurn() error = %v", err)
		}
		f.wantTurnOf(t, "Pensantus")
	}},
}

func TestAnAttackQuestionEndsWhenItsTargetFallsOrLeavesAndTheTurnGoesOn(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		for _, loss := range lostTargets {
			for _, after := range turnGoesOn {
				t.Run(k.name+", "+loss.name+", "+after.name, func(t *testing.T) {
					t.Parallel()
					f := newTargetFight(t)
					id := f.askAttack(t, "Goblin", k)
					loss.lose(t, f)
					wantEndedOnce(t, f.favorParty, id, true)
					after.do(t, f, id)
				})
			}
		}
	}
}

// dismissal takes the first wolf out of the combat: by the combat's own write, or from its owner's sheet, outside it.
type dismissal struct {
	name string
	do   func(t *testing.T, a *armed, e *playv1.Encounter)
}

var dismissals = []dismissal{
	{"the concentration ends", dismissWolves},
	{"the owner sends it away", func(t *testing.T, a *armed, _ *playv1.Encounter) {
		t.Helper()
		wolf := byLabel(t, a.get(t, a.master), "Lobo atroz 1").GetCreatureId()
		if _, err := a.bia.characters.DismissCreature(t.Context(), connect.NewRequest(&charactersv1.DismissCreatureRequest{
			CampaignId: a.campaignID, CreatureId: wolf,
		})); err != nil {
			t.Fatalf("DismissCreature() error = %v", err)
		}
	}},
}

// wolfTarget is the summoners' fight on a halfling Toren's turn, with the first wolf next to him and the Goblin.
func wolfTarget(t *testing.T) *favorFight {
	t.Helper()
	a := newSummonersOf(t, "race:halfling")
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET grid_col = 3, grid_row = 4 WHERE id = $1`, a.id(t, "Lobo atroz 1"))
	return favorFightOf(t, a, a.passTo(t, e, "Toren"))
}

func TestAnAttackQuestionEndsWhenItsTargetIsDismissedAndAnotherCreatureCanBeAttacked(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		for _, d := range dismissals {
			t.Run(k.name+", "+d.name, func(t *testing.T) {
				t.Parallel()
				f := wolfTarget(t)
				id := f.askAttack(t, "Lobo atroz 1", k)
				d.do(t, f.armed, f.e)
				wantEndedOnce(t, f.favorParty, id, true)
				f.wantAttacksAnother(t, "Goblin", id)
			})
		}
	}
}

// brisaSpell is Brisa's Guiding Bolt at the Goblin, on her turn, waiting for the question with the Inspiration spent.
func brisaSpell(t *testing.T, k askRoll) (*favorFight, string) {
	t.Helper()
	f := newTargetFight(t)
	f.e = f.passTo(t, f.e, "Brisa")
	f.prepare(t, "Brisa", f.bri, k)
	res, err := f.cast(t, f.bia, f.e, "Brisa", guidingBolt, slotOfLevel(1), f.at(t, "Goblin"), func(r *playv1.CastSpellRequest) {
		r.Roll, r.SpendFavor = &playv1.CastSpellRequest_RollInApp{RollInApp: true}, true
	})
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" || f.favorHolds(t) {
		t.Fatalf("Brisa's spell = %v, %v (Inspiration there %v); want the question with the Inspiration spent", res, err, f.favorHolds(t))
	}
	return f, id
}

func TestASpellAttackQuestionEndsWhenItsTargetFallsOrLeavesAndAnotherCreatureCanBeAttacked(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		for _, loss := range lostTargets {
			t.Run(k.name+", "+loss.name, func(t *testing.T) {
				t.Parallel()
				f, id := brisaSpell(t, k)
				loss.lose(t, f)
				wantEndedOnce(t, f.favorParty, id, true)
				res, err := f.cast(t, f.bia, f.e, "Brisa", guidingBolt, slotOfLevel(1), f.at(t, "Capitão Goblin"), func(r *playv1.CastSpellRequest) {
					r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 2}
				})
				if err != nil || res.GetHeldRollOffer().GetHoldId() == id {
					t.Errorf("Brisa's spell at another creature = %v, %v; want it accepted", res, err)
				}
			})
		}
	}
}

func TestASpellAttackQuestionStaysWhileItsTargetIsHidden(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			f, id := brisaSpell(t, k)
			f.setGoblinHidden(t, f.e, true)
			if !f.holdExists(t, id) || f.favorHolds(t) {
				t.Fatalf("after hiding the target: hold there %v, Inspiration back %v; want the question kept", f.holdExists(t, id), f.favorHolds(t))
			}
			f.setGoblinHidden(t, f.e, false)
			if _, err := f.answerHeldRoll(t, f.bia, id, k.answer); err != nil {
				t.Fatalf("the answer after the creature is shown error = %v", err)
			}
			nobodyHasQuestions(t, f.armed)
		})
	}
}

// The roller set to 0 hit points while asked is still a character in the combat: the master alone passes the turn, the question goes
// with it, and the death save of the character's next turn is accepted.
func TestAnAttackQuestionOfARollerAtZeroDoesNotHoldTheMasterOrTheDeathSave(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			f := newTargetFight(t)
			id := f.askAttack(t, "Goblin", k)
			f.correct(t, f.toren, hpIs(0))
			wantMasterPassesTheTurn(t, f.armed, f.e)
			wantEndedOnce(t, f.favorParty, id, true)
			f.e = f.passTo(t, f.e, "Toren")
			if _, err := f.deathSave(t, f.caio, f.e, "Toren", deathFace(14)); err != nil {
				t.Errorf("Toren's death save error = %v, want it accepted", err)
			}
		})
	}
}
