package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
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
