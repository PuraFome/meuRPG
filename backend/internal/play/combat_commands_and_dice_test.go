package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A creature commanded by a bonus action, typed dice for each ray and a readied release with typed dice, in a combat
// without a map: the marks and the distance said count for each target, and a check the master asks for counts its
// light and its effects on one roll. These tests need the database (MEURPG_TEST_DATABASE_URL).

// Of the three effects only Guidance counts on an ability check: Bless and Bane are for attacks and saving throws.
func TestAnAskedCheckInDimLightTakesTheDisadvantageAndTheEffectsDie(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	for _, key := range []string{guidanceKey, blessKey, baneKey} {
		r.mustGiveEffect(t, key, []*charactersv1.Character{r.toren})
	}
	id := r.askPerception(t, r.toren.GetId())
	r.h.roller.mu.Lock()
	r.h.roller.faces = nil
	r.h.roller.mu.Unlock()
	r.h.roller.queue(3, 15, 4) // Guidance's d4, then the two d20
	res, err := r.rollGroupWith(t, r.caio, id, rollIn())
	if err != nil {
		t.Fatalf("RollGroupCheck() error = %v", err)
	}
	mine := memberOf(res.GetGroupCheck(), r.toren.GetId()).GetRoll()
	if mine.GetMode() != playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE || mine.GetTotal() != 4+mine.GetModifier()+3 {
		t.Errorf("the roll = %v, want disadvantage, the 4 counted and Guidance's 3", mine)
	}
	for who, u := range map[string]*user{"the roller": r.caio, "the master": r.master} {
		roll := memberOf(r.groupView(t, u), r.toren.GetId()).GetRoll()
		var labels []string
		for _, n := range roll.GetNotes() {
			labels = append(labels, n.GetLabelPt())
		}
		if want := []string{inDimText, "Orientação +1d4: 3"}; !slices.Equal(labels, want) {
			t.Errorf("%s reads the notes %q, want %q", who, labels, want)
		}
	}
	other := jsonOf(r.groupView(t, r.ana))
	for _, word := range []string{"penumbra", "Orientação", "Bênção", "Perdição"} {
		if strings.Contains(other, word) {
			t.Errorf("another player reads %q: %s", word, other)
		}
	}
}

// The order of a commanded creature measures nothing without a map, and its attack, on its owner's turn, takes the
// cover and who is beside it from the master's marks. Its damage that drops the target takes the pair off.
func TestDistance_ACommandedCreaturesAttackGoesByTheMarks(t *testing.T) {
	t.Parallel()
	c := newOrdered(t, true)
	if got := c.cannonOf(t, c.ana).GetCommandBlock(); got != codeNone {
		t.Errorf("command_block = %v, want none", got)
	}
	c.mustBeside(t, c.e, "Canhão", "Goblin")
	if _, err := c.master.combat.SetCombatantCover(t.Context(), connect.NewRequest(&playv1.SetCombatantCoverRequest{
		CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, "Goblin"), IdempotencyKey: newKey(), Cover: playv1.CoverDegree_COVER_DEGREE_HALF,
	})); err != nil {
		t.Fatalf("SetCombatantCover() error = %v", err)
	}
	c.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, c.id(t, "Goblin"))
	c.h.roller.queue(19, 18)
	res, err := c.shoot(t, c.ana, c.shotKey(t))
	if err != nil {
		t.Fatalf("the cannon's attack: %v", err)
	}
	roll := res.GetRoll()
	wantKinds(t, "the cannon beside the goblin", roll.GetMode(), roll, rolledDisadvantage, false, sourceHostile)
	if roll.GetCover() != playv1.CoverDegree_COVER_DEGREE_HALF || roll.GetCoverSource() != playv1.CoverSource_COVER_SOURCE_MARK {
		t.Errorf("cover = %v from %v, want half from the mark", roll.GetCover(), roll.GetCoverSource())
	}
	c.h.roller.queue(6, 6)
	c.mustDamage(t, c.ana, c.e, res.GetPendingDamage().GetId(), inAppDamage)
	c.wantBeside(t, "after the goblin dropped", map[string][]string{"Canhão": {}})
	c.mustEndTurn(t, c.ana, c.e)
	_, err = c.shoot(t, c.ana, c.shotKey(t))
	wantRefused(t, "an attack of the creature after its owner's turn", err)
}

// Each ray of a cast takes its typed d20 by its own target's distance and marks: beside and prone gives advantage,
// prone and not beside disadvantage, and a plain target one die.
func TestDistance_EachTypedRayTakesItsTargetsMode(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (*armed, *playv1.Encounter, []*playv1.SpellTarget) {
		t.Helper()
		a := newRayCasters(t)
		a.forceDice(t, campaignsv1.DiceMode_DICE_MODE_PHYSICAL)
		e := a.theatreCasters(t, 2)
		for _, l := range []string{"Goblin 1", "Capitão Goblin"} {
			a.setConditions(t, e, l, proneHeld...)
		}
		a.mustBeside(t, e, "Pensantus", "Goblin 1")
		return a, e, []*playv1.SpellTarget{
			{CombatantId: a.id(t, "Goblin 1"), Darts: 1, Distance: farBeside},
			{CombatantId: a.id(t, "Capitão Goblin"), Darts: 1, Distance: farInReach},
			{CombatantId: a.id(t, "Goblin 2"), Darts: 1, Distance: farInReach},
		}
	}
	t.Run("typed for each target", func(t *testing.T) {
		t.Parallel()
		a, e, targets := setup(t)
		res := a.mustCast(t, a.ana, e, "Pensantus", scorchingRay, slotOfLevel(2), targets, withRays(rays([]int32{3, 18}, []int32{18, 3}, []int32{12})...))
		a.wantSpellResult(t, res, "Goblin 1", rolledAdvantage, sourceProne)
		a.wantSpellResult(t, res, "Capitão Goblin", rolledDisadvantage, sourceProne)
		a.wantSpellResult(t, res, "Goblin 2", rolledNormal)
		var counted []int32
		for _, tg := range res.GetCast().GetTargets() {
			r := tg.GetAttackRoll()
			counted = append(counted, r.GetTotal()-r.GetModifier())
		}
		if want := []int32{18, 3, 12}; !slices.Equal(counted, want) {
			t.Errorf("the d20 counted by ray = %v, want %v", counted, want)
		}
	})
	for name, tc := range map[string]struct {
		rolls []*playv1.RayRoll
		says  string
	}{
		"one die for the ray beside":      {rays([]int32{12}, []int32{12}, []int32{12}), "ray_rolls[0]: the roll takes 2 d20: type 2 face(s) in d20_faces"},
		"one die for the ray in reach":    {rays([]int32{12, 3}, []int32{12}, []int32{12}), "ray_rolls[1]: the roll takes 2 d20: type 2 face(s) in d20_faces"},
		"a pair for the plain target ray": {rays([]int32{12, 3}, []int32{12, 3}, []int32{12, 3}), "ray_rolls[2]: the roll takes 1 d20: type 1 face(s) in d20_faces"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, targets := setup(t)
			_, err := a.cast(t, a.ana, e, "Pensantus", scorchingRay, slotOfLevel(2), targets, withRays(tc.rolls...))
			wantRefusal(t, name, err, connect.CodeInvalidArgument, tc.says)
		})
	}
}

// A readied bow shot released with typed dice has the cover and the distance of one released with the app's.
func TestDistance_ATypedReleaseTakesTheCoverAndDistanceOfTheAppsOne(t *testing.T) {
	t.Parallel()
	release := func(t *testing.T, dice campaignsv1.DiceMode, answer func(*playv1.AnswerReactionRequest)) *playv1.CombatLogEntry {
		t.Helper()
		a, e := distanceFight(t)
		a.forceDice(t, dice)
		req := a.readyAttack(t, e)
		req.ActionKey = longbowKey
		a.mustReady(t, a.caio, req)
		a.mustEndTurn(t, a.master, e)
		if _, err := a.master.combat.SetCombatantCover(t.Context(), connect.NewRequest(&playv1.SetCombatantCoverRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Cover: playv1.CoverDegree_COVER_DEGREE_HALF,
		})); err != nil {
			t.Fatalf("SetCombatantCover() error = %v", err)
		}
		w := a.mustFire(t, e, "Toren")
		a.h.roller.queue(15, 4)
		a.mustAnswer(t, a.caio, e, w.GetId(), answer)
		return a.readiedAttackLine(t, e)
	}
	app := release(t, campaignsv1.DiceMode_DICE_MODE_APP, useFar(farLong))
	typed := release(t, campaignsv1.DiceMode_DICE_MODE_PHYSICAL, func(r *playv1.AnswerReactionRequest) {
		useSpellAnswer(r)
		r.D20Faces, r.Distance = []int32{15, 4}, farLong
	})
	for name, line := range map[string]*playv1.CombatLogEntry{"the app's dice": app, "typed dice": typed} {
		roll := line.GetAttackRoll()
		if len(roll.GetFaces()) != 2 || roll.GetTotal() != 4+roll.GetModifier() {
			t.Errorf("%s: the d20 = %v, want two with the 4 counted: the long range", name, roll)
		}
		if line.GetCover() != playv1.CoverDegree_COVER_DEGREE_HALF || line.GetCoverSource() != playv1.CoverSource_COVER_SOURCE_MARK {
			t.Errorf("%s: cover = %v from %v, want half from the mark", name, line.GetCover(), line.GetCoverSource())
		}
	}
	if app.GetAttackRoll().GetTotal() != typed.GetAttackRoll().GetTotal() || app.GetOutcome() != typed.GetOutcome() ||
		app.GetTargetArmorClass() != typed.GetTargetArmorClass() || app.GetDistanceFt() != typed.GetDistanceFt() {
		t.Errorf("the app's release %v and the typed one %v differ", app, typed)
	}
}
