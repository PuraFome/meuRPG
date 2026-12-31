package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Fear counts only while its source is in sight (SRD 5.1, Frightened). These tests need the database.

// frightenedBy gives who the frightened condition once from each source, stored as the service stores a condition
// that comes from another.
func (a *armed) frightenedBy(t *testing.T, e *playv1.Encounter, who string, sources ...string) {
	t.Helper()
	a.setConditions(t, e, who, frightenedC)
	stored := make([]string, 0, len(sources))
	for _, s := range sources {
		stored = append(stored, fmt.Sprintf(`{"condition":%q,"source_id":%q}`, frightenedC, a.id(t, s)))
	}
	a.execSQL(t, `UPDATE combatants SET condition_sources = $1::jsonb WHERE id = $2`, "["+strings.Join(stored, ",")+"]", a.id(t, who))
}

// wantFear checks Toren's attack on the target: disadvantage with the fear, or a normal roll without it.
func (a *armed) wantFear(t *testing.T, e *playv1.Encounter, target, what string, want bool) {
	t.Helper()
	tg, _ := a.firstTarget(t, a.caio, e, "Toren", target)
	mode := playv1.RollMode_ROLL_MODE_NORMAL
	if want {
		mode = playv1.RollMode_ROLL_MODE_DISADVANTAGE
	}
	if texts := sourceTextsOf(tg.GetSources()); tg.GetRollMode() != mode || strings.Contains(texts, "Amedrontado") != want {
		t.Errorf("%s: mode %v, sources %q; want mode %v and fear %v", what, tg.GetRollMode(), texts, mode, want)
	}
}

// wantStill checks that who still stands on the square.
func (a *armed) wantStill(t *testing.T, who string, col, row int32) {
	t.Helper()
	if c := byLabel(t, a.get(t, a.master), who); c.GetCol() != col || c.GetRow() != row {
		t.Errorf("%s stands on %d,%d, want %d,%d", who, c.GetCol(), c.GetRow(), col, row)
	}
}

func TestAFrighteningSourceOutOfSightTakesTheFearAway(t *testing.T) {
	t.Parallel()
	hiding := func(noticed bool) func(*testing.T, *armed, *playv1.Encounter, string) {
		return func(t *testing.T, a *armed, e *playv1.Encounter, mummy string) {
			t.Helper()
			a.execSQL(t, `INSERT INTO combat_hiding (hider_id, observer_id, encounter_id, noticed, total, passive, created_at) VALUES ($1, $2, $3, $4, 20, 10, now())`,
				a.id(t, mummy), a.id(t, "Toren"), e.GetId(), noticed)
		}
	}
	invisible := func(t *testing.T, a *armed, e *playv1.Encounter, mummy string) {
		t.Helper()
		a.setConditions(t, e, mummy, "condition:invisible")
	}
	for name, tc := range map[string]struct {
		change func(*testing.T, *armed, *playv1.Encounter, string)
		fear   bool
	}{
		"hidden and not noticed": {change: hiding(false)},
		"hidden but noticed":     {change: hiding(true), fear: true},
		"invisible":              {change: invisible},
		"invisible but outlined": {fear: true, change: func(t *testing.T, a *armed, e *playv1.Encounter, mummy string) {
			t.Helper()
			invisible(t, a, e, mummy)
			a.mustAddEffect(t, a.get(t, a.master), faerieFireKey, []string{mummy}, func(r *playv1.AddLastingEffectRequest) { r.CasterId = a.id(t, "Pensantus") })
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, mummy := glaredFight(t)
			tc.change(t, a, e, mummy)
			a.wantFear(t, e, "Goblin", name, tc.fear)
			err := a.walk(t, a.caio, e, "Toren", 9, 5)
			if !tc.fear {
				if err != nil {
					t.Errorf("a move toward a source out of sight: %v", err)
				}
				return
			}
			wantEncounterBlocked(t, err, reasonFrightened)
			a.wantStill(t, "Toren", 8, 5)
		})
	}
}

// The master's hidden mark on a frightening source changes no roll of the frightened: the player keeps the disadvantage, reads "Outra fonte" in place of the
// name and is refused no move.
func TestAFrighteningSourceTheMasterHidesIsNotNamedAndRefusesNoMove(t *testing.T) {
	t.Parallel()
	a, e, mummy := glaredFight(t)
	a.hideSet(t, e, a.id(t, mummy), true)

	tg, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
	if texts := sourceTextsOf(tg.GetSources()); tg.GetRollMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE || !strings.Contains(texts, "Outra fonte") || strings.Contains(texts, mummy) {
		t.Errorf("mode %v, sources %q; want disadvantage from an unnamed source", tg.GetRollMode(), texts)
	}
	if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
		t.Errorf("a move toward a source the player does not see: %v", err)
	}
}

func TestAWallBetweenTakesTheFearAway(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.groupVision(t, false)
	e := f.zoneFight(t)
	f.put(t, "Toren", 6, 7)
	f.put(t, "Goblin", 10, 7)
	f.frightenedBy(t, e, "Toren", "Goblin")
	if !f.seesSquare(t, f.caio, 10, 7) {
		t.Fatal("Toren's player does not see the Goblin with no wall between")
	}
	f.wantFear(t, e, "Ogro", "with no wall", true)
	for row := int32(3); row <= 11; row++ {
		f.paintWall(t, 9, row)
	}
	if f.seesSquare(t, f.caio, 10, 7) {
		t.Fatal("Toren's player sees past the wall, so the test proves nothing")
	}
	f.wantFear(t, e, "Ogro", "behind a wall", false)
}

func TestWithoutAMapFearStaysUnlessTheSourceCannotBeSeen(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		actor, condition string
		fear             bool
	}{
		"in sight":             {fear: true},
		"the frightened blind": {actor: "Toren", condition: "condition:blinded"},
		"the source invisible": {condition: "condition:invisible"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, mummy := creatureFight(t, true, "monster:mummy", false)
			a.h.roller.queue(1)
			a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
			e = a.passTo(t, e, "Toren")
			switch {
			case tc.actor != "":
				a.setConditions(t, e, tc.actor, tc.condition, frightenedC)
			case tc.condition != "":
				a.setConditions(t, e, mummy, tc.condition)
			}
			tg, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
			// A blinded attacker has a disadvantage of its own: only the fear is looked for.
			if texts := sourceTextsOf(tg.GetSources()); strings.Contains(texts, "Amedrontado") != tc.fear {
				t.Errorf("sources %q, want fear %v", texts, tc.fear)
			}
		})
	}
}

// A source that fell or left takes the disadvantage and the ban with it; the condition stays.
func TestAFrighteningSourceGoneLiftsTheFearAndKeepsTheCondition(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]func(*testing.T, *armed, *playv1.Encounter, string){
		"fell": func(t *testing.T, a *armed, _ *playv1.Encounter, mummy string) {
			t.Helper()
			a.execSQL(t, `UPDATE combatants SET defeated = true WHERE id = $1`, a.id(t, mummy))
		},
		"left": func(t *testing.T, a *armed, e *playv1.Encounter, mummy string) {
			t.Helper()
			a.removeFromCombat(t, e, mummy)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, mummy := glaredFight(t)
			gone(t, a, e, mummy)
			a.wantFear(t, e, "Goblin", name, false)
			if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
				t.Errorf("a move toward where the source was: %v", err)
			}
			if !hasCondition(a.get(t, a.master), t, "Toren", frightenedC) {
				t.Error("Toren lost the frightened condition with the source")
			}
		})
	}
}

func TestOneOfTwoSourcesInSightIsEnough(t *testing.T) {
	t.Parallel()
	a, e, mummy := creatureFight(t, false, "monster:mummy", false)
	e = a.passTo(t, e, "Toren")
	a.frightenedBy(t, e, "Toren", mummy, "Goblin")

	a.setConditions(t, e, mummy, "condition:invisible")
	a.wantFear(t, e, "Goblin", "the Goblin alone in sight", true)
	a.setConditions(t, e, "Goblin", "condition:invisible")
	tg, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
	if texts := sourceTextsOf(tg.GetSources()); strings.Contains(texts, "Amedrontado") {
		t.Errorf("neither in sight: sources %q, want no fear", texts)
	}
}

func TestEachSourceInSightBansItsOwnApproach(t *testing.T) {
	t.Parallel()
	a, e, mummy := creatureFight(t, false, "monster:mummy", false)
	e = a.passTo(t, e, "Toren")
	a.put(t, "Goblin", 4, 5) // Toren at 8,5, the mummy at 10,5
	a.frightenedBy(t, e, "Toren", mummy, "Goblin")

	for label, col := range map[string]int32{"Goblin": 7, mummy: 9} {
		blocked := wantEncounterBlocked(t, a.walk(t, a.caio, e, "Toren", col, 5), reasonFrightened)
		if got := blocked.GetCombatantIds(); !slices.Equal(got, []string{a.id(t, label), a.id(t, "Toren")}) {
			t.Errorf("toward %s the refusal names %v", label, got)
		}
		a.wantStill(t, "Toren", 8, 5)
	}
	a.setConditions(t, e, mummy, "condition:invisible")
	if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
		t.Errorf("toward the source out of sight and away from the other: %v", err)
	}
}

// Only the square asked for is compared with the start: a move away, one that ends as far (also by way of squares
// nearer) and the master's are made.
func TestAFrightenedMoveThatEndsNoNearerIsMade(t *testing.T) {
	t.Parallel()
	for name, to := range map[string]struct {
		col, row int32
		master   bool
	}{
		"away":                              {col: 7, row: 4},
		"as far":                            {col: 8, row: 6},
		"as far, by way of a nearer square": {col: 10, row: 7}, // the diagonal from 8,5 passes 9,6, beside the mummy
		"nearer, by the master's hand":      {col: 9, row: 5, master: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, _ := glaredFight(t)
			u := a.caio
			if to.master {
				u = a.master
			}
			if err := a.walk(t, u, e, "Toren", to.col, to.row); err != nil {
				t.Errorf("MoveCombatant to %d,%d: %v", to.col, to.row, err)
			}
			a.wantStill(t, "Toren", to.col, to.row)
		})
	}
}

// A frightened creature that another pushes or drags nearer to its source is not stopped.
func TestAFrightenedCreaturePushedOrDraggedNearerIsNotStopped(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		purpose      playv1.ContestPurpose
		brisa, toren [2]int32
	}{
		"pushed":  {playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE, [2]int32{2, 3}, [2]int32{3, 3}},
		"dragged": {playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE, [2]int32{4, 3}, [2]int32{3, 3}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			c := a.arena(t, arenaPlan{brisa: 20, toren: 15, pens: 12, at: map[string][2]int32{"Brisa": tc.brisa, "Toren": tc.toren, "Hobgoblin": {7, 3}}})
			c.advance(t, "Brisa")
			c.frightenedBy(t, c.e, "Toren", c.hob)
			c.h.roller.queue(18)
			started := c.mustStart(t, a.bia, func(r *playv1.StartContestRequest) {
				r.InitiatorId, r.TargetId, r.Purpose = c.id(t, "Brisa"), c.id(t, "Toren"), tc.purpose
			})
			c.h.roller.queue(2)
			c.mustRespond(t, a.caio, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2)
			if tc.purpose == playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE {
				c.mustShove(t, a.bia, started.GetContest().GetId(), playv1.ShoveOutcome_SHOVE_OUTCOME_PUSH)
			} else if _, err := c.moveTo(t, a.bia, "Brisa", 5, 3); err != nil {
				t.Fatalf("Brisa drags Toren: %v", err)
			}
			if got := c.square(t, "Toren"); got != [2]int32{4, 3} {
				t.Errorf("Toren stands on %v, want (4,3), nearer to the Hobgoblin", got)
			}
		})
	}
}

// fearRead is what a check of Toren's reads about its mode: whether it has disadvantage and whether fear is a reason.
type fearRead struct{ disadvantage, fear bool }

func checkRead(mode playv1.RollModeKind, notes []*playv1.RollNote) fearRead {
	return fearRead{
		disadvantage: mode == playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE,
		// A group check keeps the rules' own kind of the circumstance ("frightened_check"), the others write "frightened".
		fear: slices.ContainsFunc(notes, func(n *playv1.RollNote) bool {
			return n.GetKind() == "frightened" || n.GetKind() == "frightened_check"
		}),
	}
}

func rollRead(mode playv1.RollMode, sources []*playv1.AdvantageSource) fearRead {
	return fearRead{disadvantage: mode == playv1.RollMode_ROLL_MODE_DISADVANTAGE, fear: strings.Contains(sourceTextsOf(sources), "Amedrontado")}
}

// hideSource makes the source of the fear invisible, when the case is out of sight.
func hideSource(t *testing.T, a *armed, e *playv1.Encounter, source string, out bool) {
	t.Helper()
	if out {
		a.setConditions(t, e, source, "condition:invisible")
	}
}

func sceneActionFear(t *testing.T, out bool) fearRead {
	t.Helper()
	a, e, mummy := glaredFight(t)
	hideSource(t, a, e, mummy, out)
	point, actions := a.h.newScene(a.mapID, "Ponte", true, 3, sceneSpec{key: investigationKey})
	a.openScene(t, point)
	a.h.roller.queue(10, 10)
	roll, err := a.sceneRoll(t, a.caio, actions[0])
	if err != nil {
		t.Fatalf("RollSceneCheck() error = %v", err)
	}
	return rollRead(roll.GetMode(), roll.GetSources())
}

func groupCheckFear(t *testing.T, out bool) fearRead {
	t.Helper()
	a, e, mummy := glaredFight(t)
	hideSource(t, a, e, mummy, out)
	v := a.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.SkillKey = investigationKey })
	option := memberOf(v, a.toren.GetId()).GetMasterOption()
	master := checkRead(option.GetMode(), option.GetNotes())
	// The player reads no note before the roll, and the roll keeps them.
	a.h.roller.queue(10, 10)
	res, err := a.rollGroupWith(t, a.caio, v.GetId(), rollIn())
	if err != nil {
		t.Fatalf("RollGroupCheck() error = %v", err)
	}
	roll := memberOf(res.GetGroupCheck(), a.toren.GetId()).GetRoll()
	if player := checkRead(roll.GetMode(), roll.GetNotes()); player != master {
		t.Errorf("the player's roll reads %+v, the master's option %+v", player, master)
	}
	return master
}

func contestFear(t *testing.T, out bool) fearRead {
	t.Helper()
	a, e, mummy := glaredFight(t)
	hideSource(t, a, e, mummy, out)
	opt := grappleOption(a.mustOptions(t, a.caio, e, "Toren"), playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_GRAPPLE).GetRollOption()
	return checkRead(opt.GetMode(), opt.GetNotes())
}

func puzzleHintFear(t *testing.T, out bool) fearRead {
	t.Helper()
	p := newPuzzleTable(t)
	a, e, mummy := creatureFightOf(t, p.armed, false, "monster:mummy", false)
	a.h.roller.queue(1)
	a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
	e = a.passTo(t, e, "Toren")
	hideSource(t, a, e, mummy, out)
	puz := p.riddle(t, "A porta da Cripta pergunta", hintCheck(investigationKey, 15))
	p.show(t, puz.GetId())
	a.h.roller.queue(10, 10)
	res, err := p.tryHint(t, p.caio, puz.GetId(), 0)
	if err != nil {
		t.Fatalf("TryPuzzleHint() error = %v", err)
	}
	return rollRead(res.GetMode(), res.GetSources())
}

func trapSearchFear(t *testing.T, out bool) fearRead {
	t.Helper()
	r := newTrapRig(t)
	e := r.zoneFight(t)
	r.frightenedBy(t, e, "Toren", "Ogro")
	hideSource(t, r.armed, e, "Ogro", out)
	r.h.roller.queue(10, 10)
	res, err := r.caio.play.SearchForTraps(t.Context(), connect.NewRequest(&playv1.SearchForTrapsRequest{
		CampaignId: r.campaignID, IdempotencyKey: newKey(), Skill: investigation, Roll: &playv1.SearchForTrapsRequest_RollInApp{RollInApp: true},
	}))
	if err != nil {
		t.Fatalf("SearchForTraps() error = %v", err)
	}
	return rollRead(res.Msg.GetMode(), res.Msg.GetSources())
}

// Every kind of ability check reads the same sight as the attack.
func TestFearCountsInAnAbilityCheckOnlyWhileItsSourceIsInSight(t *testing.T) {
	t.Parallel()
	kinds := map[string]func(*testing.T, bool) fearRead{
		"a scene action":     sceneActionFear,
		"a group check":      groupCheckFear,
		"a contest":          contestFear,
		"a puzzle hint":      puzzleHintFear,
		"a search for traps": trapSearchFear,
	}
	for kind, read := range kinds {
		for sight, out := range map[string]bool{"in sight": false, "out of sight": true} {
			t.Run(kind+", "+sight, func(t *testing.T) {
				t.Parallel()
				if got, want := read(t, out), (fearRead{disadvantage: !out, fear: !out}); got != want {
					t.Errorf("the check reads %+v, want %+v", got, want)
				}
			})
		}
	}
}

// Out of a combat nobody stands anywhere: a frightened character keeps the disadvantage.
func TestFearOutsideAFightKeepsTheDisadvantageOfACheck(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	a.mustGiveEffect(t, frightenedC, []*charactersv1.Character{a.toren})
	point, actions := a.h.newScene(a.mapID, "Ponte", true, 3, sceneSpec{key: investigationKey})
	a.openScene(t, point)
	a.h.roller.queue(10, 10)
	roll, err := a.sceneRoll(t, a.caio, actions[0])
	if err != nil || roll.GetMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE {
		t.Fatalf("a check out of a combat = %v, %v; want disadvantage", roll, err)
	}
}

// A check that waits for a die is settled with the name it was asked with.
func TestAHeldFrightenedCheckStillNamesTheSource(t *testing.T) {
	t.Parallel()
	a, e, mummy := glaredFight(t)
	a.giveCombatantDie(t, "Toren", e)
	point, actions := a.h.newScene(a.mapID, "Ponte", true, 3, sceneSpec{key: investigationKey})
	a.openScene(t, point)
	a.h.roller.queue(10, 10)
	res, err := a.caio.play.RollSceneCheck(t.Context(), connect.NewRequest(&playv1.RollSceneCheckRequest{
		CampaignId: a.campaignID, ActionId: actions[0], IdempotencyKey: newKey(), Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true},
	}))
	if err != nil || res.Msg.GetHeldRollOffer() == nil {
		t.Fatalf("RollSceneCheck() = %v, %v; want the die's question", res, err)
	}
	done, err := a.answerHeldRoll(t, a.caio, res.Msg.GetHeldRollOffer().GetHoldId(), dieAnswer(false))
	if err != nil {
		t.Fatalf("AnswerHeldRoll() error = %v", err)
	}
	if texts := sourceTextsOf(done.GetSceneCheck().GetRoll().GetSources()); !strings.Contains(texts, "Amedrontado por "+mummy) {
		t.Errorf("the settled check reads %q, want frightened by %s", texts, mummy)
	}
}

// The master's undo of a removed fear brings its source back; a fear marked again by hand has none.
func TestUndoingTheRemovalOfFearBringsItsSourceBack(t *testing.T) {
	t.Parallel()
	a, e, mummy := glaredFight(t)
	a.setConditions(t, e, "Toren")
	a.undoLast(t, e)
	wantEncounterBlocked(t, a.walk(t, a.caio, e, "Toren", 9, 5), reasonFrightened)
	a.setConditions(t, e, mummy, "condition:invisible")
	a.wantFear(t, e, "Goblin", "the mummy unseen after the undo", false)

	a.setConditions(t, e, "Toren")
	a.setConditions(t, e, "Toren", frightenedC)
	a.wantFear(t, e, "Goblin", "marked again by hand", true)
	if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
		t.Errorf("a move with no source of the fear: %v", err)
	}
}

// Undoing the glare on a creature frightened already takes off the source it added.
func TestUndoingASecondSourceOfFearTakesItOff(t *testing.T) {
	t.Parallel()
	a, e, mummy := creatureFight(t, false, "monster:mummy", false)
	a.setConditions(t, e, "Toren", frightenedC)
	a.h.roller.queue(1)
	a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
	a.undoLast(t, e)
	e = a.passTo(t, e, "Toren")
	tg, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
	if texts := sourceTextsOf(tg.GetSources()); !strings.Contains(texts, "a fonte do medo não está registrada") {
		t.Errorf("sources %q, want the fear with no source", texts)
	}
	if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
		t.Errorf("a move toward the creature whose glare was undone: %v", err)
	}
}

// A fear that ended leaves no source behind: frightened again by another's effect, only that caster counts.
func TestAnEndedFearLeavesNoSourceBehind(t *testing.T) {
	t.Parallel()
	a, e, mummy := glaredFight(t)
	a.setConditions(t, e, "Toren")
	a.put(t, "Goblin", 4, 5) // Toren at 8,5, the mummy at 10,5
	a.mustAddEffect(t, a.get(t, a.master), fearEffect, []string{"Toren"}, func(r *playv1.AddLastingEffectRequest) { r.CasterId = a.id(t, "Goblin") })

	for _, src := range byLabel(t, a.get(t, a.master), "Toren").GetConditionSources() {
		if src.GetSourceId() == a.id(t, mummy) {
			t.Errorf("the conditions still name the mummy: %v", src)
		}
	}
	blocked := wantEncounterBlocked(t, a.walk(t, a.caio, e, "Toren", 7, 5), reasonFrightened)
	if got := blocked.GetCombatantIds(); !slices.Equal(got, []string{a.id(t, "Goblin"), a.id(t, "Toren")}) {
		t.Errorf("toward the caster the refusal names %v", got)
	}
	if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
		t.Errorf("a move toward the creature whose fear ended: %v", err)
	}
}

// A mount the player steers moves as directed: the walk is refused for the fear of the rider and for the mount's, and
// the refusal names the source and then who is frightened.
func TestAFrightenedRiderOrMountIsNotSteeredNearerTheSource(t *testing.T) {
	t.Parallel()
	for _, afraid := range []string{"Toren", "Ogro"} {
		t.Run(afraid, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			e := c.fight(t)
			c.steed(t)
			c.mustMount(t, c.caio, "Toren", "Ogro") // the pair on 7,7, the Goblin 1 on 18,5
			c.frightenedBy(t, e, afraid, "Goblin 1")

			blocked := wantEncounterBlocked(t, c.armed.walk(t, c.caio, e, "Ogro", 8, 7), reasonFrightened)
			if got := blocked.GetCombatantIds(); !slices.Equal(got, []string{c.id(t, "Goblin 1"), c.id(t, afraid)}) {
				t.Errorf("the refusal names %v, want the Goblin 1 and %s", got, afraid)
			}
			c.wantStill(t, "Ogro", 7, 7)
			if err := c.armed.walk(t, c.caio, e, "Ogro", 6, 7); err != nil {
				t.Errorf("a walk farther from the source: %v", err)
			}
		})
	}
}

// A rider who fears what the master hides walks the mount toward it, and nothing is said.
func TestARiderSteersTowardAFearedSourceTheMasterHides(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.fight(t)
	c.steed(t)
	c.mustMount(t, c.caio, "Toren", "Ogro")
	c.frightenedBy(t, e, "Toren", "Goblin 1")
	c.hide(t, "Goblin 1")
	if err := c.armed.walk(t, c.caio, e, "Ogro", 8, 7); err != nil {
		t.Errorf("a walk toward a source the player does not see: %v", err)
	}
}
