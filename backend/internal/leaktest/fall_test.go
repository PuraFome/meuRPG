package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A character that drops to 0 hit points is prone for whoever reads it in the combat, as for any condition.
func TestAFallenCharacterReadsProneAsAnyCondition(t *testing.T) {
	w := newWorld(t)
	w.withoutFog()
	toren := w.combatant(w.toren)
	must(w.master.play.AdjustCharacterVitals(t.Context(), rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: w.toren.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.toren.GetId()),
		HitPointsCurrent: proto.Int32(0),
	})))
	for _, p := range []*person{w.master, w.caio, w.ana} {
		prone := slices.ContainsFunc(w.encounterOf(p).GetCombatants(), func(c *playv1.Combatant) bool {
			return c.GetId() == toren.GetId() && slices.Contains(c.GetConditions(), "condition:prone")
		})
		if !prone {
			t.Errorf("%s does not read that Toren is prone", p.name)
		}
	}
}

// A hidden creature that falls prone is named by the combat log to the master alone: its label is in no line a player reads.
func TestAHiddenCreatureThatFellIsNamedByTheLogToTheMasterAlone(t *testing.T) {
	w := newWorld(t)
	hidden := w.combatantOf(w.encounter, w.hiddenNPC.GetId())
	must(w.master.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), TargetIds: []string{hidden.GetId()}, CatalogKey: "condition:unconscious", IdempotencyKey: newKey(),
	})))
	log := func(p *person) *playv1.ListCombatLogResponse {
		return must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()})))
	}
	named := false
	for _, round := range log(w.master).GetRounds() {
		for _, line := range round.GetEntries() {
			named = named || slices.Contains(line.GetFell(), hidden.GetLabel())
		}
	}
	if !named {
		t.Fatalf("the master's log does not name %s as fallen, so the scan proves nothing", hidden.GetLabel())
	}
	for _, p := range []*person{w.caio, w.ana} {
		if strings.Contains(jsonOf(log(p)), hidden.GetLabel()) {
			t.Errorf("%s reads the hidden creature's label in the log", p.name)
		}
	}
}
