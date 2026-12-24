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
	asked := must(m.contests.RequestGroupCheck(ctx, rq(&playv1.RequestGroupCheckRequest{
		CampaignId: z.campaign, IdempotencyKey: newKey(), SkillKey: "skill:perception", CharacterIds: []string{z.wizard.GetId()},
	}))).GetGroupCheck()
	rolled := jsonOf(must(z.ana.contests.RollGroupCheck(ctx, rq(&playv1.RollGroupCheckRequest{
		CampaignId: z.campaign, IdempotencyKey: newKey(), GroupCheckId: asked.GetId(), Roll: &playv1.CheckRollInput{Roll: &playv1.CheckRollInput_RollInApp{RollInApp: true}},
	}))))
	if !strings.Contains(rolled, "desvantagem na Percepção") {
		t.Fatalf("the roller reads %s, want the light's sentence (the positive control)", rolled)
	}
	needles := []string{"na penumbra", "no escuro", "desvantagem na Percepção"}
	requireClean(t, "the other player", "the contests", jsonOf(must(z.caio.contests.GetContestState(ctx, rq(&playv1.GetContestStateRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))), needles)
	requireClean(t, "the other player", "the combat", jsonOf(must(z.caio.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: z.campaign})))), needles)
	requireClean(t, "the other player", "the log", jsonOf(must(z.caio.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))), needles)
	requireClean(t, "the table screen", "the screen", jsonOf(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))), needles)
}
