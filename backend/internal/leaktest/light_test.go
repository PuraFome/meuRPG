package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The light where a character stands (RN-10): on a dark fog map the wizard rolls a Perception group check, which takes
// disadvantage from the light of her square. She reads why; the other player and the table screen read nothing of it.
func TestTheLightOfAPerceptionCheckReachesOnlyItsRoller(t *testing.T) {
	t.Parallel()
	z := newZoneTableOf(t, nil, acidArrow)
	ctx, m := t.Context(), z.master
	must(m.maps.SetMapFog(ctx, rq(&mapsv1.SetMapFogRequest{CampaignId: z.campaign, MapId: z.fogMap, BaseLight: mapsv1.LightLevel_LIGHT_LEVEL_DARK.Enum()})))
	point := must(m.maps.CreateMapPoint(ctx, rq(&mapsv1.CreateMapPointRequest{
		CampaignId: z.campaign, MapId: z.fogMap, Kind: mapsv1.MapPointKind_MAP_POINT_KIND_SCENE, Name: "Sala", XBp: 5000, YBp: 5000,
	}))).GetPoint()
	action := must(m.maps.AddSceneAction(ctx, rq(&mapsv1.AddSceneActionRequest{
		CampaignId: z.campaign, MapId: z.fogMap, PointId: point.GetId(), Key: "skill:perception",
	}))).GetAction()
	must(m.play.OpenScene(ctx, rq(&playv1.OpenSceneRequest{CampaignId: z.campaign, PointId: point.GetId()})))
	asked := must(m.contests.RequestGroupCheck(ctx, rq(&playv1.RequestGroupCheckRequest{
		CampaignId: z.campaign, IdempotencyKey: newKey(), SkillKey: "skill:perception", CharacterIds: []string{z.wizard.GetId()},
	}))).GetGroupCheck()
	groupOf := func(p *person) string {
		return jsonOf(must(p.contests.GetGroupCheck(ctx, rq(&playv1.GetGroupCheckRequest{CampaignId: z.campaign}))))
	}
	sceneOf := func(p *person) string {
		return jsonOf(must(p.play.GetOpenScene(ctx, rq(&playv1.GetOpenSceneRequest{CampaignId: z.campaign}))))
	}
	needles := []string{"na penumbra", "no escuro", "desvantagem na Percepção", "masterOption"}
	// Before the roll the master alone reads how the wizard's d20 is rolled.
	if got := groupOf(m); !strings.Contains(got, "masterOption") || !strings.Contains(got, "desvantagem na Percepção") {
		t.Fatalf("the master reads %s, want the mode of the member's check (the positive control)", got)
	}
	requireClean(t, "the other player", "the group check before the roll", groupOf(z.caio), needles)
	if got := groupOf(z.ana); strings.Contains(got, "masterOption") {
		t.Errorf("the roller reads the master's field: %s", got)
	}
	must(z.ana.play.RollSceneCheck(ctx, rq(&playv1.RollSceneCheckRequest{
		CampaignId: z.campaign, ActionId: action.GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true},
	})))
	rolled := jsonOf(must(z.ana.contests.RollGroupCheck(ctx, rq(&playv1.RollGroupCheckRequest{
		CampaignId: z.campaign, IdempotencyKey: newKey(), GroupCheckId: asked.GetId(), Roll: &playv1.CheckRollInput{Roll: &playv1.CheckRollInput_RollInApp{RollInApp: true}},
	}))))
	if !strings.Contains(rolled, "desvantagem na Percepção") {
		t.Fatalf("the roller reads %s, want the light's sentence (the positive control)", rolled)
	}
	for who, p := range map[string]*person{"the master": m, "the other player": z.caio} {
		if who == "the master" {
			if got := sceneOf(p); !strings.Contains(got, "DISADVANTAGE") {
				t.Errorf("the master reads %s of the scene, want the roll (the positive control)", got)
			}
			continue
		}
		requireClean(t, who, "the group check", groupOf(p), needles)
		requireClean(t, who, "the scene", sceneOf(p), needles)
	}
	requireClean(t, "the other player", "the contests", jsonOf(must(z.caio.contests.GetContestState(ctx, rq(&playv1.GetContestStateRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))), needles)
	requireClean(t, "the other player", "the combat", jsonOf(must(z.caio.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: z.campaign})))), needles)
	requireClean(t, "the other player", "the log", jsonOf(must(z.caio.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))), needles)
	requireClean(t, "the table screen", "the screen", jsonOf(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))), needles)
}

// lightReading is what the warlock's player, and the master, read of the light in a Perception check in a dim fight.
type lightReading struct {
	sources       []*playv1.AdvantageSource
	notes, master []*playv1.RollNote
}

// readInDimLight rolls the warlock's scene action and group check, with a Fog Cloud of a caster the master hides over
// their square when cloud says so.
func readInDimLight(t *testing.T, cloud bool) lightReading {
	t.Helper()
	z := newZoneTableOf(t, fogCaster)
	ctx, m := t.Context(), z.master
	if cloud {
		z.untilTurn(z.casterC)
		z.cast(m, z.casterC, "spell:fog-cloud", 1, warlockCol, warlockRow)
	}
	point := must(m.maps.CreateMapPoint(ctx, rq(&mapsv1.CreateMapPointRequest{
		CampaignId: z.campaign, MapId: z.fogMap, Kind: mapsv1.MapPointKind_MAP_POINT_KIND_SCENE, Name: "Sala", XBp: 5000, YBp: 5000,
	}))).GetPoint()
	action := must(m.maps.AddSceneAction(ctx, rq(&mapsv1.AddSceneActionRequest{
		CampaignId: z.campaign, MapId: z.fogMap, PointId: point.GetId(), Key: "skill:perception",
	}))).GetAction()
	must(m.play.OpenScene(ctx, rq(&playv1.OpenSceneRequest{CampaignId: z.campaign, PointId: point.GetId()})))
	asked := must(m.contests.RequestGroupCheck(ctx, rq(&playv1.RequestGroupCheckRequest{
		CampaignId: z.campaign, IdempotencyKey: newKey(), SkillKey: "skill:perception", CharacterIds: []string{z.warlock.GetId()},
	}))).GetGroupCheck()
	roll := must(z.caio.play.RollSceneCheck(ctx, rq(&playv1.RollSceneCheckRequest{
		CampaignId: z.campaign, ActionId: action.GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true},
	}))).GetRoll()
	must(z.caio.contests.RollGroupCheck(ctx, rq(&playv1.RollGroupCheckRequest{
		CampaignId: z.campaign, IdempotencyKey: newKey(), GroupCheckId: asked.GetId(), Roll: &playv1.CheckRollInput{Roll: &playv1.CheckRollInput_RollInApp{RollInApp: true}},
	})))
	notesOf := func(p *person) []*playv1.RollNote {
		return must(p.contests.GetGroupCheck(ctx, rq(&playv1.GetGroupCheckRequest{CampaignId: z.campaign}))).GetGroupCheck().GetMembers()[0].GetRoll().GetNotes()
	}
	return lightReading{sources: roll.GetSources(), notes: notesOf(z.caio), master: notesOf(m)}
}

// A hidden creature's cloud over a character already in dim light changes nothing of the reason their player reads
// (RN-10): field by field it is the reason of the same fight without the cloud.
func TestAHiddenCloudInDimLightLeavesTheReasonAsItWas(t *testing.T) {
	t.Parallel()
	bare, clouded := readInDimLight(t, false), readInDimLight(t, true)
	sameSource := func(a, b *playv1.AdvantageSource) bool { return proto.Equal(a, b) }
	sameNote := func(a, b *playv1.RollNote) bool { return proto.Equal(a, b) }
	if len(bare.sources) != 1 || len(bare.notes) != 1 {
		t.Fatalf("with no cloud the player reads %v and %v, want the dim light (the positive control)", bare.sources, bare.notes)
	}
	if !slices.EqualFunc(clouded.sources, bare.sources, sameSource) {
		t.Errorf("with the cloud the player reads %v of the scene roll, want %v", clouded.sources, bare.sources)
	}
	if !slices.EqualFunc(clouded.notes, bare.notes, sameNote) {
		t.Errorf("with the cloud the player reads %v of the group roll, want %v", clouded.notes, bare.notes)
	}
	if slices.EqualFunc(clouded.master, bare.master, sameNote) {
		t.Errorf("the master reads %v with and without the cloud, want the cloud (the positive control)", clouded.master)
	}
}
