package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The answer of a feature's offer is an action of its own: its undo, in the comparison of the undo, puts the creature
// back and opens the offer again, and the undo of the hit then takes the offer away (#869). The features are invented.
func TestUndoOfAFeaturesAnswer(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		effect func() []int // the faces the server rolls for the answer
		save   bool
		choice playv1.HitRiderChoice
	}{
		"applied":     {choice: featurePush},
		"refused":     {choice: featureDecline},
		"failed save": {choice: featurePush, save: true, effect: func() []int { return []int{1} }},
		"passed save": {choice: featurePush, save: true, effect: func() []int { return []int{20} }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			effect := moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)
			if tc.save {
				effect = saveEffect()
			}
			a := sturdyFight(t, effect)
			e := a.start(t, sturdyPlan(a, 4))
			w := newUndoWatch(t, a)
			a.hitFoe(t, e, "Goblin")
			id := a.oneFeatureOffer(t, a.caio).GetId()
			w.run(t, "the answer", nil, func() { a.answerWithFaces(t, e, id, tc.choice, tc.effect) })
			a.wantAnswerUndone(t, id)
			a.mustUndo(t, e) // the hit's damage
			if got := a.featureOffers(t, a.master); len(got) != 0 {
				t.Errorf("offers after the hit's undo = %v, want none", got)
			}
		})
	}
}

// answerWithFaces is Caio's player's answer of the offer, with the faces the server rolls for it, if any.
func (a *armed) answerWithFaces(t *testing.T, e *playv1.Encounter, id string, choice playv1.HitRiderChoice, faces func() []int) {
	t.Helper()
	if faces != nil {
		a.h.roller.queue(faces()...)
	}
	if _, err := a.useFeature(t, a.caio, e, id, choice, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
}

// wantAnswerUndone checks what the undo of an answer leaves: the Goblin where it stood and the same offer open.
func (a *armed) wantAnswerUndone(t *testing.T, id string) {
	t.Helper()
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("the Goblin stands at %v, want (4, 3)", got)
	}
	if got := a.oneFeatureOffer(t, a.caio).GetId(); got != id {
		t.Errorf("offer = %s, want %s open again", got, id)
	}
}

// Undoing an applied "once a turn" opens the offers it closed and gives the turn's use back.
func TestUndoOfAOnceATurnPushOpensTheClosedOffers(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 5, rules.ExtraDamageOncePerTurn))
	e := a.start(t, sturdyPlan(a, 4))
	w := newUndoWatch(t, a)
	a.hitFoe(t, e, "Goblin")
	a.hitFoe(t, e, "Goblin")
	offers := a.featureOffers(t, a.caio)
	w.run(t, "the push", nil, func() {
		if _, err := a.useFeature(t, a.caio, e, offers[0].GetId(), featurePush, nil); err != nil {
			t.Fatalf("UseHitRider() error = %v", err)
		}
	})
	if got := a.featureOffers(t, a.caio); len(got) != 2 {
		t.Fatalf("offers = %v, want both open", got)
	}
	if _, err := a.useFeature(t, a.caio, e, offers[1].GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider(the second) error = %v", err)
	}
}

// The undo of the hit takes the offer it opened with it. Expected to pass before the answer's undo exists.
func TestUndoOfTheHitTakesItsOpenOffer(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	e := a.start(t, sturdyPlan(a, 4))
	w := newUndoWatch(t, a)
	pd := a.hitFor(t, a.caio, e, "Ragna", greataxe, "Goblin")
	w.run(t, "the damage with its offer", nil, func() { a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(2)) })
	if got := a.featureOffers(t, a.master); len(got) != 0 {
		t.Errorf("offers = %v, want none", got)
	}
}

// A warlock with Repelling Blast hits one goblin with two beams on a map: each hit offers, 10 ft then 5 ft moves it
// 15 ft, and a miss offers none (#869). Expected to pass.
func TestTwoBeamsOfARepellingBlastPushInTurn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		second int32 // the face of the second beam
		offers int
		col    int32 // the Goblin's, after the offers are answered
	}{
		"both hit":          {second: 15, offers: 2, col: 8},
		"the second misses": {second: 1, offers: 1, col: 7},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := repellingFight(t)
			a.repellingBeam(t, e, 15)
			a.repellingBeam(t, e, tc.second)
			offers := a.featureOffers(t, a.ana)
			if len(offers) != tc.offers || offers[0].GetMaxFt() != 10 || offers[0].GetActionNamePt() == "" {
				t.Fatalf("offers = %v, want %d of 10 ft", offers, tc.offers)
			}
			a.pushByEachBeam(t, e, offers)
			if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{tc.col, 3} {
				t.Errorf("the Goblin stands at %v, want (%d, 3)", got, tc.col)
			}
		})
	}
}

// repellingFight is Pensantus, a warlock with Repelling Blast, on turn two squares from the Goblin on a map.
func repellingFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.heroWith(t, a.campaignID, "Pensantus", classLevel("class:warlock", 5, ""), abilities(10, 14, 12, 10, 16), nil, []string{blast},
			[]string{"feature:eldritch-invocation-repelling-blast"})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	a.goblin = a.master.npc(t, a.campaignID, "Goblin", 60, 12)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1}, reveal: []string{"Goblin"},
		players: map[string]int32{"Pensantus": 20, "Brisa": 15, "Toren": 10},
		at:      map[string][2]int32{"Pensantus": {3, 3}, "Goblin": {5, 3}, "Brisa": {3, 7}, "Toren": {3, 8}},
	})
	return a, e
}

// repellingBeam is one beam on the Goblin, with its damage when it hits.
func (a *armed) repellingBeam(t *testing.T, e *playv1.Encounter, face int32) {
	t.Helper()
	res := a.mustAttack(t, a.ana, e, "Pensantus", blast, "Goblin", d20(face))
	if pd := res.GetPendingDamage(); pd != nil {
		a.mustDamage(t, a.ana, e, pd.GetId(), typedDamage(3))
	}
}

// pushByEachBeam applies the first offer whole and the second, if there is one, 5 ft.
func (a *armed) pushByEachBeam(t *testing.T, e *playv1.Encounter, offers []*playv1.HitRiderOffer) {
	t.Helper()
	if _, err := a.useFeature(t, a.ana, e, offers[0].GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	if len(offers) < 2 {
		return
	}
	if _, err := a.useFeature(t, a.ana, e, offers[1].GetId(), featurePush, five(5)); err != nil {
		t.Fatalf("UseHitRider(the second) error = %v", err)
	}
}

// A hit whose damage lands as 0 still offers: no offer there would tell that the target is immune. Expected to pass.
func TestAHitForNoDamageStillOffers(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	p := sturdyPlan(a, 8)
	p.setup, p.at = true, nil
	e := a.start(t, p)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = "monster:stone-golem", 1, "Pedra", new(false)
	})
	a.begin(t, a.get(t, a.master))
	a.put(t, "Ragna", 3, 3)
	a.put(t, "Pedra", 4, 3)
	a.put(t, "Goblin", 3, 8)
	e = a.get(t, a.master)
	before := byLabel(t, e, "Pedra").GetHitPointsCurrent()
	pd := a.mustAttack(t, a.caio, e, "Ragna", greataxe, "Pedra", d20(20)).GetPendingDamage()
	a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(2))
	if now := byLabel(t, a.get(t, a.master), "Pedra").GetHitPointsCurrent(); now != before {
		t.Fatalf("the golem went from %d to %d hit points: the fixture's damage is not 0", before, now)
	}
	a.oneFeatureOffer(t, a.caio)
}

// A target hidden after the offer opened: the attacker's player reads no offer, and an answer is refused as one that
// does not exist. Expected to pass.
func TestATargetHiddenAfterTheOfferOpened(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	e := a.start(t, sturdyPlan(a, 4))
	a.hitFoe(t, e, "Goblin")
	id := a.oneFeatureOffer(t, a.caio).GetId()
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: true,
	})); err != nil {
		t.Fatalf("SetCombatantHidden() error = %v", err)
	}
	if got := a.featureOffers(t, a.caio); len(got) != 0 {
		t.Errorf("offers = %v, want none", got)
	}
	_, hidden := a.useFeature(t, a.caio, e, id, featurePush, nil)
	_, bogus := a.useFeature(t, a.caio, e, newKey(), featurePush, nil)
	wantRiderOver(t, "the hidden target's offer", hidden)
	if hidden.Error() != bogus.Error() {
		t.Errorf("refusals differ: %q and %q", hidden, bogus)
	}
}
