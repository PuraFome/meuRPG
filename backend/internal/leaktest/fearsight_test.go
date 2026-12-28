package leaktest

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Fear and the source the player does not see (SRD 5.1, Frightened; RN-10): the roll, the move options and the move
// tell Caio nothing of who frightens his paladin.

const fearText = "Amedrontado"

func (rt *rollsTable) moveOptionsOf(p *person, label string) *playv1.GetMoveOptionsResponse {
	return must(p.combat.GetMoveOptions(rt.t.Context(), rq(&playv1.GetMoveOptionsRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label]})))
}

// standAt has the master put the combatant on the square.
func (rt *rollsTable) standAt(label string, col, row int32) {
	must(rt.master.combat.MoveCombatant(rt.t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: row, Forced: true,
	})))
}

// walkTo has p move the combatant on its own movement.
func (rt *rollsTable) walkTo(p *person, label string, col, row int32) error {
	_, err := p.combat.MoveCombatant(rt.t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: row,
	}))
	return err
}

func sourcesText(sources []*playv1.AdvantageSource) string {
	var out []string
	for _, s := range sources {
		out = append(out, s.GetTextPt())
	}
	return strings.Join(out, "; ")
}

func TestAFrighteningSourceTheMasterHidesStaysTheMasters(t *testing.T) {
	rt := newRollsTable(t)
	w, m, caio := rt.world, rt.master, rt.caio
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.toTurn(labelToren)
	rt.standAt("EscondidoA", 3, 8) // three squares south of Toren, who may walk nearer
	name := rt.combatantOf(m, "EscondidoA").GetLabel()
	before := rt.moveOptionsOf(caio, labelToren)
	rt.sourced(labelToren, "EscondidoA", "condition:frightened")

	// The positive control: the master reads who frightens.
	if got := sourcesText(rt.targetOf(m, labelToren, dagger, "Bandido").GetSources()); !strings.Contains(got, name) {
		t.Errorf("the master reads %q, want the name of the source", got)
	}
	if after := rt.moveOptionsOf(caio, labelToren); !proto.Equal(&playv1.GetMoveOptionsResponse{Reachable: after.GetReachable()}, &playv1.GetMoveOptionsResponse{Reachable: before.GetReachable()}) {
		t.Errorf("Caio's squares changed with a source he does not see: %v, were %v", after.GetReachable(), before.GetReachable())
	}
	options := rt.targetOf(caio, labelToren, dagger, "Bandido")
	roll := rt.mustAttack(caio, labelToren, dagger, "Bandido", []int32{4, 5}, nil)
	for what, sources := range map[string][]*playv1.AdvantageSource{"the options": options.GetSources(), "the roll": roll.GetRoll().GetSources()} {
		if !hasSource(sources, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE) || strings.Contains(sourcesText(sources), fearText) {
			t.Errorf("Caio reads %s as %q, want one other source", what, sourcesText(sources))
		}
	}
	for what, body := range map[string]string{
		"the options": protojson.Format(rt.optionsOf(caio, labelToren)), "the roll": protojson.Format(roll), "the move options": protojson.Format(rt.moveOptionsOf(caio, labelToren)),
	} {
		for _, secret := range []string{name, rt.ids["EscondidoA"]} {
			if strings.Contains(body, secret) {
				t.Errorf("Caio's %s holds %q", what, secret)
			}
		}
	}
	if err := rt.walkTo(caio, labelToren, 3, 6); err != nil {
		t.Errorf("a move toward a source Caio does not see: %v", err)
	}
	rt.ask(t, "a source of fear the master hides")
	t.Run("canaries are reachable", func(t *testing.T) { checkCanariesAreReachable(t, w, rt.got) })
}

// A source that hid from the character is out of its sight: the roll and the move read as with no source near.
func TestAFrighteningSourceHiddenFromTheCharacterReadsAsNone(t *testing.T) {
	rt := newRollsTable(t)
	caio := rt.caio
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.toTurn(labelToren)
	rt.standAt("Bandido", 3, 8)
	before := rt.moveOptionsOf(caio, labelToren)
	rt.sourced(labelToren, "Bandido", "condition:frightened")
	if got := sourcesText(rt.targetOf(caio, labelToren, dagger, "Esqueleto").GetSources()); !strings.Contains(got, fearText) {
		t.Fatalf("with the source in sight Caio reads %q, want the fear (the positive control)", got)
	}
	if _, err := rt.pool.Exec(t.Context(), `INSERT INTO combat_hiding (hider_id, observer_id, encounter_id, noticed, total, passive, created_at) VALUES ($1, $2, $3, false, 20, 10, now())`,
		rt.ids["Bandido"], rt.ids[labelToren], rt.encounter.GetId()); err != nil {
		t.Fatal(err)
	}
	check := func(what string, sources []*playv1.AdvantageSource) {
		if got := sourcesText(sources); strings.Contains(got, fearText) || hasSource(sources, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE) {
			t.Errorf("Caio reads %s as %q, want no source of fear", what, got)
		}
	}
	check("the options", rt.targetOf(caio, labelToren, dagger, "Esqueleto").GetSources())
	if roll, err := rt.attack(caio, labelToren, dagger, "Esqueleto", []int32{4}, nil); err != nil {
		t.Errorf("a normal roll of one die: %v", err)
	} else {
		check("the roll", roll.GetRoll().GetSources())
	}
	if after := rt.moveOptionsOf(caio, labelToren); !proto.Equal(&playv1.GetMoveOptionsResponse{Reachable: after.GetReachable()}, &playv1.GetMoveOptionsResponse{Reachable: before.GetReachable()}) {
		t.Errorf("Caio's squares changed with a source hidden from him: %v, were %v", after.GetReachable(), before.GetReachable())
	}
	if err := rt.walkTo(caio, labelToren, 3, 6); err != nil {
		t.Errorf("a move toward a source hidden from Toren: %v", err)
	}
}
