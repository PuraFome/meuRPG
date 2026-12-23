package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// A Hide, a trap search and an escape are rolls of the turn: their questions end when the roller can no longer make them.

// turnDice gives Toren what makes his roll wait (a die, or a 1 for the Lucky question) and the Inspiration when spent.
func turnDice(t *testing.T, f *favorFight, die, spent bool) {
	t.Helper()
	face := 1
	if die {
		f.giveCombatantDie(t, "Toren", f.e)
		face = 3
	}
	faces := []int{face}
	if spent {
		f.give(t, f.toren)
		faces = append(faces, face)
	}
	f.h.roller.queue(faces...)
}

// hideAsks is Toren's Hide that waits for a question.
func hideAsks(t *testing.T, die, spent bool) (*favorFight, string) {
	t.Helper()
	f := newHalflingFavorFight(t)
	turnDice(t, f, die, spent)
	res, err := f.caio.contests.Hide(t.Context(), connect.NewRequest(&playv1.HideRequest{
		CampaignId: f.campaignID, EncounterId: f.e.GetId(), IdempotencyKey: newKey(), CombatantId: f.id(t, "Toren"),
		ActionKey: contestrule.ActionHide, Roll: rollIn(), SpendFavor: spent,
	}))
	if err != nil || res.Msg.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("Hide() = %v, %v; want the question", res, err)
	}
	return f, res.Msg.GetHeldRollOffer().GetHoldId()
}

// takesDown sets the character to 0 hit points, as the master's correction does.
func takesDown(t *testing.T, a *armed, characterID string) {
	t.Helper()
	if _, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: a.campaignID, CharacterId: characterID, IdempotencyKey: newKey(),
		ExpectedRevision: a.master.revisionOf(t, a.campaignID, characterID), HitPointsCurrent: proto.Int32(0),
	})); err != nil {
		t.Fatalf("AdjustCharacterVitals() error = %v", err)
	}
}

func incapacitates(t *testing.T, f *favorFight) {
	t.Helper()
	if _, err := f.master.combat.SetCombatantConditions(t.Context(), connect.NewRequest(&playv1.SetCombatantConditionsRequest{
		CampaignId: f.campaignID, EncounterId: f.e.GetId(), CombatantId: f.id(t, "Toren"), IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{"condition:incapacitated"}},
	})); err != nil {
		t.Fatalf("SetCombatantConditions() error = %v", err)
	}
}

// wantNextRoll has Toren roll a group check, which a question of his would refuse.
func wantNextRoll(t *testing.T, f *favorFight) {
	t.Helper()
	check := f.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{f.toren.GetId()} })
	f.h.roller.queue(9)
	if _, err := f.rollGroupWith(t, f.caio, check.GetId(), rollIn()); err != nil {
		t.Errorf("Toren's next check error = %v, want it accepted", err)
	}
}

func TestAHideQuestionEndsWhenItsRollerCannotHide(t *testing.T) {
	t.Parallel()
	ways := []struct {
		name string
		do   func(t *testing.T, f *favorFight)
	}{
		{"the roller falls", func(t *testing.T, f *favorFight) { t.Helper(); takesDown(t, f.armed, f.toren.GetId()) }},
		{"the roller is incapacitated", incapacitates},
	}
	for _, w := range ways {
		for _, k := range heldSaveKinds {
			t.Run(w.name+" with "+k.name, func(t *testing.T) {
				t.Parallel()
				f, id := hideAsks(t, k.die, k.spent)
				w.do(t, f)
				wantQuestionOver(t, f.favorParty, id, k.spent)
				nobodyHasQuestions(t, f.armed)
				wantNextRoll(t, f)
			})
		}
	}
}

func TestATrapSearchQuestionOfACombatEndsWhenItsRollerFalls(t *testing.T) {
	t.Parallel()
	for _, spent := range []bool{false, true} {
		t.Run(map[bool]string{false: "with no Inspiration", true: "with the Inspiration spent"}[spent], func(t *testing.T) {
			t.Parallel()
			r := halflingSearch(t)
			r.start(t, plan{
				npcs: []*playv1.Participant{{CharacterId: r.capitao.GetId()}}, npcRolls: []int{2},
				players: map[string]int32{"Toren": 18, "Pensantus": 8, "Brisa": 9},
			})
			id := askLuckyInASearch(t, r, spent)
			takesDown(t, r.armed, r.toren.GetId())
			wantQuestionOver(t, favorPartyOf(t, r.armed), id, spent)
			nobodyHasQuestions(t, r.armed)
		})
	}
}

// escapeAsks is Toren, grappled by the Goblin, trying to escape on his turn with a roll that waits for a question.
func escapeAsks(t *testing.T, die, spent bool) (*favorFight, *cx, string) {
	t.Helper()
	f := newHalflingFavorFight(t)
	c := &cx{armed: f.armed, e: f.e}
	c.advance(t, "Goblin")
	started, err := c.grapple(t, c.master, "Goblin", "Toren", 15)
	if err != nil {
		t.Fatalf("the Goblin's grapple error = %v", err)
	}
	c.mustRespond(t, c.caio, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2)
	c.advance(t, "Toren")
	turnDice(t, f, die, spent)
	res := c.mustStart(t, c.caio, func(r *playv1.StartContestRequest) {
		r.InitiatorId, r.Purpose, r.Skill = c.id(t, "Toren"), playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE, playv1.ContestSkill_CONTEST_SKILL_ATHLETICS
		r.SpendFavor = spent
	})
	if res.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("the escape = %v, want the question", res)
	}
	return f, c, res.GetHeldRollOffer().GetHoldId()
}

func TestAnEscapeQuestionEndsWithTheGrapple(t *testing.T) {
	t.Parallel()
	ways := []struct {
		name string
		do   func(t *testing.T, c *cx)
	}{
		{"the master releases the grapple", func(t *testing.T, c *cx) {
			t.Helper()
			if _, err := c.master.contests.ReleaseGrapple(t.Context(), connect.NewRequest(&playv1.ReleaseGrappleRequest{
				CampaignId: c.campaignID, EncounterId: c.e.GetId(), IdempotencyKey: newKey(), GrappledId: c.id(t, "Toren"),
			})); err != nil {
				t.Fatalf("ReleaseGrapple() error = %v", err)
			}
		}},
		{"the grappler falls", func(t *testing.T, c *cx) {
			t.Helper()
			if _, err := c.adjustHP(t, c.e, "Goblin", damageHP(100)); err != nil {
				t.Fatalf("AdjustCombatantHitPoints(Goblin) error = %v", err)
			}
		}},
	}
	for _, w := range ways {
		for _, k := range heldSaveKinds {
			t.Run(w.name+" with "+k.name, func(t *testing.T) {
				t.Parallel()
				f, c, id := escapeAsks(t, k.die, k.spent)
				w.do(t, c)
				wantQuestionOver(t, f.favorParty, id, k.spent)
				nobodyHasQuestions(t, f.armed)
				wantNextRoll(t, f)
			})
		}
	}
}
