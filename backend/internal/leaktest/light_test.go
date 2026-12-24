package leaktest

import (
	"strings"
	"testing"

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
