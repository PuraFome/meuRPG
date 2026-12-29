package leaktest

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A frightened rider, or a frightened mount its player steers, and a source the master hides (RN-10): the walk nearer
// goes, and the answer of the walk, the combat, the log and the options say nothing of the source.

func TestAFrightenedRiderWalksTheMountTowardAHiddenSource(t *testing.T) {
	checkAFrightenedPairAndAHiddenSource(t, labelToren)
}

func TestAFrightenedMountIsWalkedTowardAHiddenSource(t *testing.T) {
	checkAFrightenedPairAndAHiddenSource(t, "Lobo")
}

// mountTorenOnTheWolf has the wolf as Toren's willing Large mount on (7,9), with him on it, and the hidden goblin north
// of the pair on (7,3), in the line of sight of both.
func (rt *rollsTable) mountTorenOnTheWolf() {
	ctx := rt.t.Context()
	rt.toTurn(labelToren)
	if _, err := rt.pool.Exec(ctx, `UPDATE combatants SET size = 'large', side = 'party' WHERE id = $1`, rt.ids["Lobo"]); err != nil {
		rt.t.Fatal(err)
	}
	rt.standAt(labelToren, 6, 9)
	rt.standAt("Lobo", 7, 9)
	rt.standAt("EscondidoA", 7, 3)
	must(rt.master.combat.SetCombatantMount(ctx, rq(&playv1.SetCombatantMountRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids["Lobo"], IdempotencyKey: newKey(), Kind: "controlled"})))
	must(rt.caio.combat.MountCombatant(ctx, rq(&playv1.MountCombatantRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), RiderId: rt.ids[labelToren], MountId: rt.ids["Lobo"], IdempotencyKey: newKey()})))
}

// walkAnswer has Caio walk the mount one square north, toward the goblin, and returns the answer.
func (rt *rollsTable) walkAnswer() (*playv1.MoveCombatantResponse, error) {
	res, err := rt.caio.combat.MoveCombatant(rt.t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids["Lobo"], IdempotencyKey: newKey(), Col: 7, Row: 8,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func checkAFrightenedPairAndAHiddenSource(t *testing.T, afraid string) {
	t.Helper()
	rt := newRollsTable(t)
	caio := rt.caio
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.mountTorenOnTheWolf()

	// The same walk with no fear at all, and then the pair is put back.
	offered := rt.moveOptionsOf(caio, "Lobo")
	calm, err := rt.walkAnswer()
	if err != nil {
		t.Fatalf("the walk with no fear: %v", err)
	}
	rt.standAt("Lobo", 7, 9)
	before := rt.moveOptionsOf(caio, "Lobo")

	rt.sourced(afraid, "EscondidoA", "condition:frightened")
	if got := rt.combatantOf(rt.master, afraid).GetConditionSources(); len(got) != 1 {
		t.Fatalf("the master reads the sources %v, want one (the positive control)", got)
	}
	after := rt.moveOptionsOf(caio, "Lobo")
	if !proto.Equal(after, before) || len(offered.GetReachable()) == 0 {
		t.Errorf("Caio's move options changed with a source he does not see: %v, were %v", after, before)
	}
	walked, err := rt.walkAnswer()
	if err != nil {
		t.Fatalf("a walk toward a source the master hides: %v", err)
	}
	if walked.GetStoppedEarly() != calm.GetStoppedEarly() || walked.GetProvoked() != calm.GetProvoked() || walked.GetLockedDoor() != calm.GetLockedDoor() {
		t.Errorf("the walk answers %v %v %v, and with no fear %v %v %v",
			walked.GetStoppedEarly(), walked.GetProvoked(), walked.GetLockedDoor(), calm.GetStoppedEarly(), calm.GetProvoked(), calm.GetLockedDoor())
	}
	for _, c := range rt.encounterOf(caio).GetCombatants() {
		if got := c.GetConditionSources(); len(got) != 0 {
			t.Errorf("Caio reads the sources %v of a source he does not see", got)
		}
	}
	rt.wantNoWordOf(t, afraid, walked, after)

	// The positive control of the walk: once the goblin shows itself, the same walk is refused, naming it and who fears it.
	rt.standAt("Lobo", 7, 9)
	rt.setHidden(t, "EscondidoA", false)
	_, err = rt.walkAnswer()
	wantFearRefusal(t, err, rt.ids["EscondidoA"], rt.ids[afraid])
}

// wantNoWordOf asks that nothing Caio reads after the walk holds the hidden goblin's name or id.
func (rt *rollsTable) wantNoWordOf(t *testing.T, afraid string, walked *playv1.MoveCombatantResponse, options proto.Message) {
	t.Helper()
	caio, name := rt.caio, rt.combatantOf(rt.master, "EscondidoA").GetLabel()
	bodies := map[string]string{
		"the walk": protojson.Format(walked), "the move options": protojson.Format(options), "the combat": protojson.Format(rt.encounterOf(caio)),
		"the log": protojson.Format(rt.logOf(caio)), "the options": protojson.Format(rt.optionsOf(caio, labelToren)),
	}
	if afraid == labelToren {
		sources := rt.targetOf(caio, labelToren, dagger, "Bandido").GetSources()
		if !hasSource(sources, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE) || strings.Contains(sourcesText(sources), fearText) {
			t.Errorf("Caio reads the sources of his attack as %q, want one other source", sourcesText(sources))
		}
		bodies["the attack's sources"] = sourcesText(sources)
	}
	for what, body := range bodies {
		for _, secret := range []string{name, rt.ids["EscondidoA"]} {
			if strings.Contains(body, secret) {
				t.Errorf("Caio's %s holds %q", what, secret)
			}
		}
	}
}

// wantFearRefusal asks the refusal of a walk nearer to a source of fear that the player sees.
func wantFearRefusal(t *testing.T, err error, source, afraid string) {
	t.Helper()
	var connectErr *connect.Error
	if errors.As(err, &connectErr) {
		for _, d := range connectErr.Details() {
			v, detailErr := d.Value()
			if b, ok := v.(*playv1.EncounterBlocked); detailErr == nil && ok && b.GetReason() == playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_FRIGHTENED {
				if got := b.GetCombatantIds(); !slices.Equal(got, []string{source, afraid}) {
					t.Errorf("the refusal names %v, want the source and who fears it", got)
				}
				return
			}
		}
	}
	t.Errorf("the walk toward a source Caio sees: %v, want it refused for the fear", err)
}
