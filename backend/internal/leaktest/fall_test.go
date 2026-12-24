package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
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

// A trap catches two creatures and both fall; the master then hides one. The players who read the firing's line read the
// other among the fallen, and the hidden one's label is in no line of theirs.
func TestAHiddenCreatureThatFellIsNamedByTheLogToTheMasterAlone(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	seen := w.combatantOf(w.encounter, w.seenNPC.GetId())
	dragon := slices.IndexFunc(w.encounter.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetBestiaryCreatureKey() == dragonKey })
	other := w.encounter.GetCombatants()[dragon]
	trap := w.point(w.fogMap, mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, w.secrets.public("fall-trap-name"), w.secrets.public("fall-trap-description"), 9, 9, func(r *mapsv1.CreateMapPointRequest) {
		r.Trap = w.trapSpec()
		r.Trap.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: "condition:unconscious"}}}
	})
	must(w.master.play.FireTrap(ctx, rq(&playv1.FireTrapRequest{CampaignId: w.campaign, MapId: w.fogMap, PointId: trap.GetId(), TargetIds: []string{seen.GetId(), other.GetId()}, IdempotencyKey: newKey()})))
	must(w.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: other.GetId(), IdempotencyKey: newKey(), Hidden: true})))
	log := func(p *person) *playv1.ListCombatLogResponse {
		return must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()})))
	}
	fallen := func(p *person) (out []string) {
		for _, round := range log(p).GetRounds() {
			for _, line := range round.GetEntries() {
				out = append(out, line.GetFell()...)
			}
		}
		return out
	}
	if got := fallen(w.master); !slices.Contains(got, seen.GetLabel()) || !slices.Contains(got, other.GetLabel()) {
		t.Fatalf("the master's log names %q as fallen, so the scan proves nothing", got)
	}
	if got := fallen(w.ana); !slices.Contains(got, seen.GetLabel()) {
		t.Fatalf("Ana reads the falls %q, not the goblin she sees, so the scan proves nothing", got)
	}
	for _, p := range []*person{w.caio, w.ana} {
		if strings.Contains(jsonOf(log(p)), other.GetLabel()) {
			t.Errorf("%s reads the hidden creature's label in the log", p.name)
		}
	}
}
