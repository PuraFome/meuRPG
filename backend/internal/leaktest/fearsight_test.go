package leaktest

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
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

// A player's creature reads its checks as its owner: a source of fear the owner does not see is not named to them.
func TestAFrighteningSourceOfACreatureTheMasterHidesStaysTheMasters(t *testing.T) {
	w, creatureID := commandedWorld(t)
	foe := w.foeOf()
	if _, err := w.pool.Exec(t.Context(), `UPDATE combatants SET hidden = true WHERE id = $1`, foe.GetId()); err != nil {
		t.Fatal(err)
	}
	w.checkTheOwnerReadsNoSource(t, creatureID, foe)
}

// The creature sees the source behind a wall that its owner's characters do not see past.
func TestAFrighteningSourceOfACreatureOutOfItsOwnersSightIsNotNamed(t *testing.T) {
	w, creatureID := commandedWorldIn(t, playv1.EncounterMode_ENCOUNTER_MODE_UNSPECIFIED, func(w *world) {
		ctx, m := w.t.Context(), w.master
		img := m.upload(w.campaign, "img.png", pngOf(240, 160, 3))
		w.fogMap = must(m.maps.CreateMap(ctx, rq(&mapsv1.CreateMapRequest{CampaignId: w.campaign, Name: "Estrada", ImageId: img}))).GetMap().GetId()
		must(m.maps.SetMapRevealed(ctx, rq(&mapsv1.SetMapRevealedRequest{CampaignId: w.campaign, MapId: w.fogMap, Revealed: true})))
		must(m.maps.SetMapGrid(ctx, rq(&mapsv1.SetMapGridRequest{CampaignId: w.campaign, MapId: w.fogMap, Columns: caveColumns})))
		var wall [][2]int32
		for row := range caveGrid.Rows {
			wall = append(wall, [2]int32{12, int32(row)})
		}
		w.paint(w.fogMap, mapsv1.MapLayer_MAP_LAYER_WALL, 1, wall)
		must(m.maps.SetMapFog(ctx, rq(&mapsv1.SetMapFogRequest{CampaignId: w.campaign, MapId: w.fogMap, FogEnabled: new(true), BaseLight: mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT.Enum()})))
		must(m.play.SetCurrentMap(ctx, rq(&playv1.SetCurrentMapRequest{CampaignId: w.campaign, MapId: w.fogMap})))
	})
	foe := w.foeOf()
	w.placeForced(w.master, w.encounter.GetId(),
		placement{w.combatantNamed("Pensantus"), 3, 5}, placement{w.combatantNamed("Toren"), 5, 5}, placement{creatureID, 14, 5}, placement{foe.GetId(), 16, 5})
	for _, c := range w.commandedCombat(w.ana).GetCombatants() {
		if c.GetId() == foe.GetId() {
			t.Fatal("the owner sees the foe past the wall, so the test proves nothing")
		}
	}
	w.checkTheOwnerReadsNoSource(t, creatureID, foe)
}

// foeOf is the NPC of the combat, as the master reads it.
func (w *world) foeOf() *playv1.Combatant {
	w.t.Helper()
	for _, c := range w.commandedCombat(w.master).GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_NPC {
			return c
		}
	}
	w.t.Fatal("no NPC in the combat")
	return nil
}

// checkTheOwnerReadsNoSource frightens the creature of foe, which holds it, and reads the notes of its escape as the master
// and as its owner.
func (w *world) checkTheOwnerReadsNoSource(t *testing.T, creatureID string, foe *playv1.Combatant) {
	t.Helper()
	ctx := t.Context()
	must(w.master.combat.SetCombatantConditions(ctx, rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: creatureID, IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{"condition:frightened", "condition:grappled"}},
	})))
	stored := fmt.Sprintf(`[{"condition":"condition:frightened","source_id":%q}]`, foe.GetId())
	if _, err := w.pool.Exec(ctx, `UPDATE combatants SET condition_sources = $1::jsonb WHERE id = $2`, stored, creatureID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `INSERT INTO combat_holds (grappled_id, encounter_id, grappler_id, created_at) VALUES ($1, $2, $3, now())`,
		creatureID, w.encounter.GetId(), foe.GetId()); err != nil {
		t.Fatal(err)
	}
	read := func(p *person) string {
		return protojson.Format(must(p.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: creatureID}))))
	}
	// The positive control: the master reads who frightens, in the notes of the escape.
	if got := read(w.master); !strings.Contains(got, fearText+" por "+foe.GetLabel()) {
		t.Errorf("the master reads %s, want the name of the source", got)
	}
	got := read(w.ana)
	if !strings.Contains(got, "Outra fonte") {
		t.Errorf("the owner reads %s, want one other source", got)
	}
	for _, secret := range []string{fearText, foe.GetLabel(), foe.GetId()} {
		if strings.Contains(got, secret) {
			t.Errorf("the owner's turn options hold %q: %s", secret, got)
		}
	}
}

// Frightened is its owner's to read, and so is where it comes from: a companion's player reads neither, whatever became
// of the source (RN-10).
func TestTheSourceOfAConditionIsReadWithTheCondition(t *testing.T) {
	remove := func(rt *rollsTable) {
		must(rt.master.combat.RemoveCombatant(rt.t.Context(), rq(&playv1.RemoveCombatantRequest{
			CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids["Bandido"], IdempotencyKey: newKey(),
		})))
	}
	for name, tc := range map[string]sourceRow{
		"a source in sight": {source: "Bandido", kept: true},
		"a hidden source":   {source: "EscondidoA"},
		"a removed source":  {source: "Bandido", after: remove},
	} {
		t.Run(name, func(t *testing.T) { checkSourceReaders(t, tc) })
	}
}

// sourceRow is who frightens Toren, what happens to it, and whether his player then reads where the fear comes from.
type sourceRow struct {
	source string
	after  func(rt *rollsTable)
	kept   bool
}

func checkSourceReaders(t *testing.T, tc sourceRow) {
	t.Helper()
	rt := newRollsTable(t)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.toTurn(labelToren)
	rt.sourced(labelToren, tc.source, "condition:frightened")
	if got := rt.combatantOf(rt.master, labelToren).GetConditionSources(); len(got) != 1 {
		t.Fatalf("the master reads the sources %v, want one (the positive control)", got)
	}
	if tc.after != nil {
		tc.after(rt)
	}
	ana := rt.combatantOf(rt.ana, labelToren)
	if got := ana.GetConditionSources(); len(got) != 0 {
		t.Errorf("Ana reads the sources %v of a condition she does not read", got)
	}
	if body := protojson.Format(ana); strings.Contains(body, fearText) {
		t.Errorf("Ana reads the fear: %s", body)
	}
	want := 0
	if tc.kept {
		want = 1
	}
	if got := rt.combatantOf(rt.caio, labelToren).GetConditionSources(); len(got) != want {
		t.Errorf("Caio reads the sources %v, want %d", got, want)
	}
}
