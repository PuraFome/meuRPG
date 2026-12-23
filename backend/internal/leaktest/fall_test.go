package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A character that drops to 0 hit points is prone for whoever reads it in the combat, as for any condition; the table screen
// has no conditions.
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
	if screen := protojsonText(w.readScreen(t, "after the fall", w.tvReader(), nil)); contains([]byte(screen), "condition:prone") {
		t.Error("the table screen carries the condition")
	}
}
