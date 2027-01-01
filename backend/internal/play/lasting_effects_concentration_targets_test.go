package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who is under a concentration (#1921, RN-10): the combatant that holds it lists them, all for the
// master, and for its own player only those they see under an effect whose name they read. These
// tests need the database.

// underOf reads label's list as u.
func (a *armed) underOf(t *testing.T, u *user, label string) []string {
	t.Helper()
	return byLabel(t, a.get(t, u), label).GetConcentrationTargetIds()
}

// wantUnder checks that u reads the labelled combatants under label's concentration, in whatever order.
func (a *armed) wantUnder(t *testing.T, when string, u *user, label string, labels ...string) {
	t.Helper()
	var want []string
	for _, c := range a.get(t, u).GetCombatants() {
		if slices.Contains(labels, c.GetLabel()) {
			want = append(want, c.GetId())
		}
	}
	got := slices.Clone(a.underOf(t, u, label))
	slices.Sort(got)
	slices.Sort(want)
	if len(want) != len(labels) || !slices.Equal(got, want) {
		t.Errorf("%s: the list of %s = %v, want %v (%v)", when, label, got, want, labels)
	}
}

// byPensantus is a Teia of Pensantus's concentration with the given audience, which the table reads as "Teia".
func (a *armed) byPensantus(t *testing.T, target string, visible bool, audience playv1.EffectAudience) {
	t.Helper()
	a.mustAddEffect(t, a.get(t, a.master), webSpell, []string{target}, func(r *playv1.AddLastingEffectRequest) {
		r.CasterId, r.PlayerVisible, r.Audience, r.PlayerLabel = a.id(t, "Pensantus"), &visible, audience, "Teia"
	})
}

const (
	toAll   = playv1.EffectAudience_EFFECT_AUDIENCE_ALL
	toOwner = playv1.EffectAudience_EFFECT_AUDIENCE_OWNER
)

func TestTheConcentrationListsWhoIsUnderItForTheMasterAndItsOwnPlayer(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	a.closeFight(t)
	a.byPensantus(t, "Goblin", true, toAll)
	a.byPensantus(t, "Pensantus", true, toAll)
	a.byPensantus(t, "Toren", true, toAll)
	for name, u := range map[string]*user{"the master": a.master, "Pensantus's player": a.ana} {
		a.wantUnder(t, name, u, "Pensantus", "Pensantus", "Toren", "Goblin")
		a.wantUnder(t, name+", a combatant that holds nothing", u, "Toren")
	}
	for name, u := range map[string]*user{"Toren's player": a.caio, "Brisa's player": a.bia} {
		for _, c := range a.get(t, u).GetCombatants() {
			if got := c.GetConcentrationTargetIds(); len(got) != 0 {
				t.Errorf("%s reads the list %v on %s, want none", name, got, c.GetLabel())
			}
		}
	}
}

// RN-10: an effect the master hides, or one whose name is its owner's alone, on a creature the caster's
// player sees gives them the answer of a fight without it.
func TestRN10_AnUnreadableEffectLeavesNoSignInTheCastersList(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		visible  bool
		audience playv1.EffectAudience
	}{
		"hidden by the master": {false, toAll},
		"for its owner alone":  {true, toOwner},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCasters(t)
			a.closeFight(t)
			a.byPensantus(t, "Toren", true, toAll)
			without := a.underOf(t, a.ana, "Pensantus")
			a.byPensantus(t, "Goblin", tc.visible, tc.audience)
			if got := a.underOf(t, a.ana, "Pensantus"); !slices.Equal(got, without) {
				t.Errorf("the caster's player reads %v, want %v as without the effect", got, without)
			}
			a.wantUnder(t, "the caster's player", a.ana, "Pensantus", "Toren")
			a.wantUnder(t, "the master", a.master, "Pensantus", "Toren", "Goblin")
		})
	}
}

// RN-10: a creature the caster's player does not see is not in their list.
func TestRN10_AnUnseenTargetIsNotInTheCastersList(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.byPensantus(t, "Toren", true, toAll)
	a.byPensantus(t, "Goblin", true, toAll)
	a.wantUnder(t, "while seen", a.ana, "Pensantus", "Toren", "Goblin")
	hideAgain(t, a, e, "Goblin")
	a.wantUnder(t, "while hidden", a.ana, "Pensantus", "Toren")
	a.wantUnder(t, "the master", a.master, "Pensantus", "Toren", "Goblin")
}

func TestTheConcentrationListsTheCreatureAMarkIsOn(t *testing.T) {
	t.Parallel()
	a := newHitCasters(t, markShape, hitMod(trigMarked))
	e := a.hitFight(t)
	a.castMark(t, e, 1, "Goblin")
	a.wantUnder(t, "the caster's player", a.ana, "Pensantus", "Pensantus", "Goblin")
	a.wantUnder(t, "the master", a.master, "Pensantus", "Pensantus", "Goblin")
	hideAgain(t, a, e, "Goblin")
	a.wantUnder(t, "the marked creature hidden", a.ana, "Pensantus", "Pensantus")
	if got := a.underOf(t, a.caio, "Pensantus"); len(got) != 0 {
		t.Errorf("another player reads %v, want none", got)
	}
}

// RN-10: a readable effect with no label leaves a goblin no name and no card for the caster's player.
func TestRN10_AnEffectWithNoNameOnACreatureIsNotInTheCastersList(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.byPensantus(t, "Toren", true, toAll)
	a.mustAddEffect(t, e, webSpell, []string{"Goblin"}, func(r *playv1.AddLastingEffectRequest) {
		visible := true
		r.CasterId, r.PlayerVisible, r.Audience = a.id(t, "Pensantus"), &visible, toAll
	})
	a.wantUnder(t, "the caster's player", a.ana, "Pensantus", "Toren")
	a.wantUnder(t, "the master", a.master, "Pensantus", "Toren", "Goblin")
}

// The SRD's Hunter's Mark is no effect: the mark held by the ranger's concentration lists its creature.
func TestTheConcentrationListsTheCreatureAHuntersMarkIsOn(t *testing.T) {
	t.Parallel()
	a := newRangers(t)
	e := a.castersFight(t, 1)
	a.passTo(t, e, "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", huntersMark, slotOfLevel(1), a.at(t, "Goblin"), noCastRoll)
	a.wantUnder(t, "the caster's player", a.bia, "Brisa", "Goblin")
	a.wantUnder(t, "the master", a.master, "Brisa", "Goblin")
	if got := a.underOf(t, a.ana, "Brisa"); len(got) != 0 {
		t.Errorf("another player reads %v, want none", got)
	}
	hideAgain(t, a, e, "Goblin")
	a.wantUnder(t, "the marked creature hidden", a.bia, "Brisa")
	a.wantUnder(t, "the master", a.master, "Brisa", "Goblin")
}

// RN-10: a creature in the fog is not in the list of a caster whose player does not see it.
func TestRN10_ATargetInTheFogIsNotInTheCastersList(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.fight(t)
	f.stage(t)
	f.mustAddEffect(t, f.get(t, f.master), webSpell, []string{"Capitão Goblin", "Goblin 2"}, func(r *playv1.AddLastingEffectRequest) {
		visible := true
		r.CasterId, r.PlayerVisible, r.Audience, r.PlayerLabel = f.id(t, "Toren"), &visible, toAll, "Teia"
	})
	f.wantUnder(t, "Toren's player", f.caio, "Toren", "Goblin 2")
	f.wantUnder(t, "the master", f.master, "Toren", "Capitão Goblin", "Goblin 2")
}

// A creature of a player's holds a concentration: its player reads who is under it.
func TestTheConcentrationOfAPlayersCreatureListsWhoIsUnderIt(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	a.summonersFight(t)
	e := a.turnOf(t, "Sálvia")
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	const wolf = "Lobo atroz 1"
	a.mustAddEffect(t, e, webSpell, []string{"Goblin"}, func(r *playv1.AddLastingEffectRequest) {
		visible := true
		r.CasterId, r.PlayerVisible, r.Audience, r.PlayerLabel = a.id(t, wolf), &visible, toAll, "Teia"
	})
	a.wantUnder(t, "the creature's player", a.bia, wolf, "Goblin")
	a.wantUnder(t, "the master", a.master, wolf, "Goblin")
	if got := a.underOf(t, a.caio, wolf); len(got) != 0 {
		t.Errorf("another player reads %v, want none", got)
	}
}
