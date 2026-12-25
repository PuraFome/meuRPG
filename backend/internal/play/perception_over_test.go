package play

import (
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The light of the roller's square beside the other circumstances and the other ways a check is rolled, and the
// master who types the dice for a player.

func (r *lightRig) askPerception(t *testing.T, characterID string) string {
	t.Helper()
	return r.mustRequestGroup(t, func(q *playv1.RequestGroupCheckRequest) {
		q.SkillKey, q.CharacterIds, q.Group = perceiveKey, []string{characterID}, new(false)
	}).GetId()
}

func TestInspirationCancelsTheLightOfAPerceptionCheck(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	if err := favorPartyOf(t, r.armed).grant(r.toren.GetId()); err != nil {
		t.Fatalf("GrantFavor() error = %v", err)
	}
	r.h.roller.queue(15)
	res, err := sceneRollWith(r.armed, r.caio, r.campaignID, r.seen, newKey(), &playv1.RollSceneCheckRequest{Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true}, SpendFavor: true})
	if err != nil {
		t.Fatalf("RollSceneCheck() error = %v", err)
	}
	if got := res.GetRoll(); got.GetMode() != playv1.RollMode_ROLL_MODE_NORMAL || ownLight(t, got.GetSources()) != inDimText {
		t.Errorf("the roll = %v, want a normal roll with the light and the Inspiration listed", got)
	}
}

func TestAHelpCancelsTheLightOfAPerceptionCheck(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	e := r.fight(t)
	r.fog(t, mapsv1.LightLevel_LIGHT_LEVEL_DARK)
	if _, err := r.caio.contests.Help(t.Context(), connect.NewRequest(&playv1.HelpRequest{
		CampaignId: r.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), CombatantId: r.id(t, "Toren"),
		Kind: playv1.HelpKind_HELP_KIND_CHECK, AllyId: r.id(t, "Pensantus"), TaskKey: perceiveKey,
	})); err != nil {
		t.Fatalf("Help() error = %v", err)
	}
	r.h.roller.queue(15)
	got := r.roll(t, r.ana, r.seen)
	if got.GetMode() != playv1.RollMode_ROLL_MODE_NORMAL || ownLight(t, got.GetSources()) != inDimText {
		t.Errorf("the helped roll in the dark = %v, want a normal roll with the light listed", got)
	}
}

// In a combat the light is read on the combat's map, whatever map the open scene is on.
func TestAPerceptionCheckInACombatReadsTheCombatsMapNotTheScenes(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	r.fight(t)
	other := r.h.newMapOf(r.campaignID, 24, 1200, 800)
	x, y := sq(12, 7)
	point, err := r.mc(r.master).CreateMapPoint(t.Context(), connect.NewRequest(&mapsv1.CreateMapPointRequest{
		CampaignId: r.campaignID, MapId: other, Kind: mapsv1.MapPointKind_MAP_POINT_KIND_SCENE, Name: "Outra sala", XBp: x, YBp: y,
	}))
	if err != nil {
		t.Fatalf("CreateMapPoint() error = %v", err)
	}
	added, err := r.mc(r.master).AddSceneAction(t.Context(), connect.NewRequest(&mapsv1.AddSceneActionRequest{
		CampaignId: r.campaignID, MapId: other, PointId: point.Msg.GetPoint().GetId(), Key: perceiveKey, MaxAttempts: new(int32(0)),
	}))
	if err != nil {
		t.Fatalf("AddSceneAction() error = %v", err)
	}
	if _, err := r.master.play.OpenScene(t.Context(), connect.NewRequest(&playv1.OpenSceneRequest{CampaignId: r.campaignID, PointId: point.Msg.GetPoint().GetId()})); err != nil {
		t.Fatalf("OpenScene() error = %v", err)
	}
	r.wantRoll(t, "the combat's dim map, the scene's unfogged one", r.roll(t, r.caio, added.Msg.GetAction().GetId()), inDimText)
}

func TestAGroupCheckOfPerceptionWithTypedDiceAndForAPlayer(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	id := r.askPerception(t, r.toren.GetId())
	one := &playv1.CheckRollInput{Roll: &playv1.CheckRollInput_D20Faces{D20Faces: &playv1.D20Faces{Faces: []int32{15}}}}
	if _, err := r.rollGroupWith(t, r.caio, id, one); err == nil {
		t.Errorf("one typed die in dim light was taken, want it refused")
	}
	r.h.roller.queue(15, 4)
	res, err := r.master.contests.RollForPlayer(t.Context(), connect.NewRequest(&playv1.RollForPlayerRequest{
		CampaignId: r.campaignID, IdempotencyKey: newKey(), GroupCheckId: id, CharacterId: r.toren.GetId(), Roll: rollIn(),
	}))
	if err != nil {
		t.Fatalf("RollForPlayer() error = %v", err)
	}
	mine := res.Msg.GetGroupCheck().GetMembers()[0].GetRoll()
	if len(mine.GetFaces()) != 2 || mine.GetTotal() != 4+mine.GetModifier() {
		t.Errorf("the master's roll for the player = %v, want disadvantage", mine)
	}
}

// The master who types a player's dice reads the mode of that member's check, and nobody else does.
func TestTheMasterReadsTheModeOfAMembersCheck(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	id := r.askPerception(t, r.toren.GetId())
	option := r.groupView(t, r.master).GetMembers()[0].GetMasterOption()
	if option.GetMode() != playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE || len(option.GetNotes()) != 1 || option.GetNotes()[0].GetLabelPt() != inDimText {
		t.Errorf("the master's option = %v, want disadvantage from the dim light", option)
	}
	for _, m := range r.groupView(t, r.caio).GetMembers() {
		if m.GetMasterOption() != nil {
			t.Errorf("the player's copy carries the master's option: %v", m)
		}
	}
	r.mustRollGroup(t, r.caio, id, 9)
	if m := r.groupView(t, r.master).GetMembers()[0]; m.GetMasterOption() != nil {
		t.Errorf("the option of a member who answered = %v, want none", m.GetMasterOption())
	}
}
