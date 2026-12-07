package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// With "Sempre", a bard of the actor's own side (switch "também nas jogadas de aliados" on) never stands for the master's
// check: only a window of a reactor of the other side does. The pure rule first (no database), then each path that adds the check.

func TestNoOtherSideWindowIsTrueUnlessAReactorOfTheOtherSideOpened(t *testing.T) {
	t.Parallel()
	actor := playdb.Combatant{Side: "players"}
	own := windowSpec{kind: reaction.CuttingWords, reactor: &playdb.Combatant{Side: "players"}}
	other := windowSpec{kind: reaction.CuttingWords, reactor: &playdb.Combatant{Side: "enemies"}}
	check := windowSpec{kind: reaction.MasterCheck}
	for _, tc := range []struct {
		name  string
		specs []windowSpec
		want  bool
	}{
		{"no window", nil, true},
		{"an own-side bard only", []windowSpec{own}, true},
		{"the master's check only", []windowSpec{check}, true},
		{"a bard of the other side", []windowSpec{other}, false},
		{"both sides", []windowSpec{own, other}, false},
	} {
		if got := noOtherSideWindow(tc.specs, actor); got != tc.want {
			t.Errorf("%s: noOtherSideWindow = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// passAll answers every open window of Brisa and of the master with a pass, until nothing waits.
func (a *armed) passAll(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	for range 8 {
		w := a.cutWindowOfBrisa(t)
		u := a.bia
		if w == nil {
			w, u = a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK), a.master
		}
		if w == nil {
			return
		}
		a.mustAnswer(t, u, e, w.GetId(), passAnswer)
	}
}

// wantBardAndMasterCheck says both Brisa's window and the master's check wait.
func (a *armed) wantBardAndMasterCheck(t *testing.T, what string) {
	t.Helper()
	if a.cutWindowOfBrisa(t) == nil {
		t.Errorf("%s: no Cutting Words window for Brisa", what)
	}
	if w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK); w == nil {
		t.Errorf("%s: no master's check: an own-side bard's window stood for it", what)
	}
}

func TestSempreAsksTheMasterAlongsideAnAlliesBardOnAnAttack(t *testing.T) {
	t.Parallel()
	a, e := allyFight(t, newAllyPlan(charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ONLY_ATTACKS))
	a.setRules(t, enemyReactionsAlways)
	a.changeBrisa(t, a.bia, alliesSwitch(true))
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(15))
	a.wantBardAndMasterCheck(t, "the attack on the Goblin")
}

func TestSempreAsksTheMasterAlongsideAnAlliesBardOnADamage(t *testing.T) {
	t.Parallel()
	a, e := allyFight(t, newAllyPlan(charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL))
	a.setRules(t, enemyReactionsAlways)
	a.changeBrisa(t, a.bia, alliesSwitch(true))
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(15))
	a.passAll(t, e)
	a.mustDamage(t, a.caio, e, a.firstPending(t), typedDamage(4))
	a.wantBardAndMasterCheck(t, "the damage on the Goblin")
}

func TestSempreAsksTheMasterAlongsideAnAlliesBardOnASpellAttack(t *testing.T) {
	t.Parallel()
	p := newAllyPlan(charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ONLY_ATTACKS)
	p.goblin = [2]int32{9, 3}
	p.pensCastsAcidArrow = true
	a, e := allyFight(t, p)
	a.setRules(t, enemyReactionsAlways)
	a.changeBrisa(t, a.bia, alliesSwitch(true))
	e = a.passTo(t, e, "Pensantus")
	if _, err := a.cast(t, a.ana, e, "Pensantus", acidArrow, slotOfLevel(2), a.at(t, "Goblin"), d20Face(11)); err != nil {
		t.Fatalf("CastSpell(acid arrow) error = %v", err)
	}
	a.wantBardAndMasterCheck(t, "the spell attack on the Goblin")
}

func TestSempreAsksTheMasterAlongsideAnAlliesBardOnACheck(t *testing.T) {
	t.Parallel()
	c := cuttingArena(t, charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL)
	c.setRules(t, enemyReactionsAlways)
	c.changeBrisa(t, c.bia, alliesSwitch(true))
	if _, err := c.grapple(t, c.caio, "Toren", c.hob, 10); err != nil {
		t.Fatalf("StartContest(Toren) error = %v", err)
	}
	c.wantBardAndMasterCheck(t, "Toren's grapple on the Hobgoblin")
}

// TestSempreHoldsAnAttackUntilBrisaAndTheMasterAnswered: Brisa answers first and the master's check still holds the attack (the
// pause after her answer tells the players nothing); the master's tap then rolls it and the hit asks for its damage.
func TestSempreHoldsAnAttackUntilBrisaAndTheMasterAnswered(t *testing.T) {
	t.Parallel()
	a, e := allyFight(t, newAllyPlan(charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ONLY_ATTACKS))
	a.setRules(t, enemyReactionsAlways)
	a.changeBrisa(t, a.bia, alliesSwitch(true))
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(15))
	a.wantBardAndMasterCheck(t, "the attack on the Goblin")
	a.mustAnswer(t, a.bia, e, a.cutWindowOfBrisa(t).GetId(), passAnswer)
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK)
	if w == nil || !w.GetAnswerNow() {
		t.Fatalf("after Brisa's answer the master's window = %v, want the check to answer now", w)
	}
	if n := a.countOf(t, `SELECT count(*) FROM pending_damages`); n != 0 {
		t.Fatalf("pending damages after Brisa's answer = %d, want 0: the master's check still holds the roll", n)
	}
	a.passAll(t, e)
	if n := a.countOf(t, `SELECT count(*) FROM pending_damages`); n != 1 {
		t.Errorf("pending damages after both answers = %d, want the hit's 1", n)
	}
}

// TestSempreAsksBrisaFirstOnASpellAttackAndTheMasterAfterHer: the cut is answered before the master's check, as in the other
// rolls; the cast happens once, after both.
func TestSempreAsksBrisaFirstOnASpellAttackAndTheMasterAfterHer(t *testing.T) {
	t.Parallel()
	p := newAllyPlan(charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ONLY_ATTACKS)
	p.goblin = [2]int32{9, 3}
	p.pensCastsAcidArrow = true
	a, e := allyFight(t, p)
	a.setRules(t, enemyReactionsAlways)
	a.changeBrisa(t, a.bia, alliesSwitch(true))
	e = a.passTo(t, e, "Pensantus")
	if _, err := a.cast(t, a.ana, e, "Pensantus", acidArrow, slotOfLevel(2), a.at(t, "Goblin"), d20Face(11)); err != nil {
		t.Fatalf("CastSpell(acid arrow) error = %v", err)
	}
	a.wantBardAndMasterCheck(t, "the spell attack on the Goblin")
	cut := a.cutWindowOfBrisa(t)
	// answer_now is the master's to read: the master's view of both windows says which one is answered first.
	if mcut, check := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS), a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK); !mcut.GetAnswerNow() || check.GetAnswerNow() {
		t.Fatalf("answer_now: Brisa's cut = %v, the master's check = %v; want the cut first", mcut.GetAnswerNow(), check.GetAnswerNow())
	}
	a.mustAnswer(t, a.bia, e, cut.GetId(), passAnswer)
	if check := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK); check == nil || !check.GetAnswerNow() {
		t.Fatalf("after Brisa's answer the master's check = %v, want it to answer now", check)
	}
	a.passAll(t, e)
	a.wantTheCastOnce(t, nil)
}

// TestSempreDropsTheMastersCheckWhenABardOfTheOtherSideCutsASpellAttack: an enemy bard's window stands for the check on a player's
// spell attack on it, as a reactor of the other side always did.
func TestSempreDropsTheMastersCheckWhenABardOfTheOtherSideCutsASpellAttack(t *testing.T) {
	t.Parallel()
	var bard *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, scores16(), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt},
			[]string{acidArrow}, []string{acidArrow})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores16(), []string{rapier}, nil)
		bard = loreBardEnemy(t, a)
	})
	a.setRules(t, enemyReactionsAlways)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bard.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:  []string{"Bardo"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Bardo": {4, 3}, "Pensantus": {10, 3}, "Brisa": {4, 9}},
	})
	e = a.passTo(t, e, "Pensantus")
	if _, err := a.cast(t, a.ana, e, "Pensantus", acidArrow, slotOfLevel(2), a.at(t, "Bardo"), d20Face(15)); err != nil {
		t.Fatalf("CastSpell(acid arrow) error = %v", err)
	}
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS) == nil {
		t.Fatalf("the master's windows = %v, want the enemy bard's Cutting Words", a.windows(t, a.master))
	}
	if w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK); w != nil {
		t.Errorf("the master's check = %v, want none: the other side's bard stands for it", w)
	}
}
