package leaktest

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The revision a player of a fog map reads does not go up for what happens out of their sight (RN-10). These tests read
// it as it comes, never through reads(), which takes it out.

// darkTable is a fight on a dark map: the seen creature stands out of every player's sight and the dragon, hidden, too.
type darkTable struct {
	*quietSaveTable
	// shown and hidden are two NPCs out of every player's sight.
	shown, hidden string
}

func newDarkTable(t *testing.T) *darkTable {
	t.Helper()
	q := newQuietSaveTable(t, true)
	d := &darkTable{quietSaveTable: q, shown: q.seenNPC(t), hidden: q.dragon}
	q.w.encounter = q.read()
	// A wider grid, so that who the app places away from the players stands beyond their sight.
	d.exec(t, `UPDATE encounters SET grid_columns = 60, grid_rows = 40 WHERE id = $1`, q.encounter)
	d.exec(t, `UPDATE maps SET grid_columns = 60 WHERE id = $1`, q.w.fogMap)
	must(q.w.master.maps.SetMapFog(t.Context(), rq(&mapsv1.SetMapFogRequest{
		CampaignId: q.w.campaign, MapId: q.w.fogMap, FogEnabled: new(true), GroupVision: new(false), BaseLight: mapsv1.LightLevel_LIGHT_LEVEL_DARK.Enum(),
	})))
	q.w.placeForced(q.w.master, q.encounter, placement{d.shown, 22, 2}, placement{d.hidden, 20, 5})
	return d
}

// revisions are Ana's and Caio's, as each reads them.
func (d *darkTable) revisions(t *testing.T) [2]int32 {
	t.Helper()
	return [2]int32{d.w.ana.currentEncounter(d.w).GetRevision(), d.w.caio.currentEncounter(d.w).GetRevision()}
}

// mustNotSee fails when a player is told of one of the creatures.
func (d *darkTable) mustNotSee(t *testing.T, ids ...string) {
	t.Helper()
	for _, p := range []*person{d.w.ana, d.w.caio} {
		for _, c := range p.currentEncounter(d.w).GetCombatants() {
			if slices.Contains(ids, c.GetId()) {
				t.Fatalf("%s sees %s at %d,%d, out of sight by the test's own setup", p.name, c.GetLabel(), c.GetCol(), c.GetRow())
			}
		}
	}
}

func (d *darkTable) setHiddenCall(t *testing.T, hidden bool, one string, band ...string) {
	t.Helper()
	must(d.w.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: d.w.campaign, EncounterId: d.encounter, IdempotencyKey: newKey(), Hidden: hidden, CombatantId: one, CombatantIds: band,
	})))
}

// addMonsters puts monsters in the fight and returns their ids; the players see none of them.
func (d *darkTable) addMonsters(t *testing.T, hidden bool, count int32) []string {
	t.Helper()
	ids := must(d.w.master.combat.AddMonsters(t.Context(), rq(&playv1.AddMonstersRequest{
		CampaignId: d.w.campaign, EncounterId: d.encounter, CreatureKey: "monster:giant-bat", Count: count, Name: "Morcego", Hidden: &hidden, IdempotencyKey: newKey(),
	}))).GetCombatantIds()
	return ids
}

func (d *darkTable) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := d.w.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// TestRN10_TheRevisionStaysForWhatTheMasterDoesInTheDark has one row for each call of the master about a creature that no
// player sees: the players' revision is the same before and after.
func TestRN10_TheRevisionStaysForWhatTheMasterDoesInTheDark(t *testing.T) {
	d := newDarkTable(t)
	ctx := t.Context()
	m, campaign, enc := d.w.master, d.w.campaign, d.encounter
	var added []string
	undo := func() {
		log := must(m.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: campaign, EncounterId: enc})))
		must(m.combat.UndoLastAction(ctx, rq(&playv1.UndoLastActionRequest{CampaignId: campaign, EncounterId: enc, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
	}
	rows := []struct {
		name string
		call func()
	}{
		{"add monsters, hidden", func() { added = d.addMonsters(t, true, 1) }},
		{"add monsters, shown", func() { added = append(added, d.addMonsters(t, false, 1)...) }},
		{"add combatants", func() {
			ch, _ := d.w.npc("dark-added", &charactersv1.BasicSheet{HitPointsMax: 10, ArmorClass: 12, SpeedFt: 30})
			shown := false
			must(m.combat.AddCombatants(ctx, rq(&playv1.AddCombatantsRequest{
				CampaignId: campaign, EncounterId: enc, IdempotencyKey: newKey(), Participants: []*playv1.Participant{{CharacterId: ch.GetId(), Hidden: &shown}},
			})))
		}},
		{"show by the row's button", func() { d.setHiddenCall(t, false, d.hidden) }},
		{"hide again", func() { d.setHiddenCall(t, true, d.hidden) }},
		{"show a band", func() { d.setHiddenCall(t, false, "", d.hidden, added[0]) }},
		{"hide a band", func() { d.setHiddenCall(t, true, "", d.hidden, added[0]) }},
		{"side", func() {
			must(m.combat.SetCombatantSide(ctx, rq(&playv1.SetCombatantSideRequest{CampaignId: campaign, EncounterId: enc, CombatantId: d.shown, IdempotencyKey: newKey(), Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY})))
		}},
		{"late initiative", func() {
			d.exec(t, `UPDATE combatants SET initiative = NULL, initiative_face = NULL WHERE id = $1`, d.shown)
			must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
				CampaignId: campaign, EncounterId: enc, CombatantId: d.shown, IdempotencyKey: newKey(), Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 3},
			})))
		}},
		{"correct an initiative", func() {
			req := &playv1.CorrectInitiativeRequest{CampaignId: campaign, EncounterId: enc, CombatantId: d.shown, IdempotencyKey: newKey(), Total: new(int32(2)), DryRun: true}
			answer := must(m.combat.CorrectInitiative(ctx, rq(req))).GetCorrection()
			req.DryRun, req.Expected, req.IdempotencyKey = false, answer, newKey()
			must(m.combat.CorrectInitiative(ctx, rq(req)))
		}},
		{"order of a tie", func() {
			d.exec(t, `UPDATE combatants SET initiative = 1, initiative_bonus = 0 WHERE id IN ($1, $2)`, d.shown, d.hidden)
			must(m.combat.SetInitiativeOrder(ctx, rq(&playv1.SetInitiativeOrderRequest{CampaignId: campaign, EncounterId: enc, IdempotencyKey: newKey(), CombatantIds: []string{d.hidden, d.shown}})))
		}},
		{"conditions", func() {
			must(m.combat.SetCombatantConditions(ctx, rq(&playv1.SetCombatantConditionsRequest{
				CampaignId: campaign, EncounterId: enc, CombatantId: d.shown, IdempotencyKey: newKey(), Conditions: &playv1.ConditionList{Keys: []string{"condition:prone"}},
			})))
		}},
		{"hit points", func() {
			must(m.combat.AdjustCombatantHitPoints(ctx, rq(&playv1.AdjustCombatantHitPointsRequest{
				CampaignId: campaign, EncounterId: enc, CombatantId: d.shown, IdempotencyKey: newKey(), Change: &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 1},
			})))
		}},
		{"undo hit points", undo},
		{"cover", func() {
			must(m.combat.SetCombatantCover(ctx, rq(&playv1.SetCombatantCoverRequest{CampaignId: campaign, EncounterId: enc, CombatantId: d.shown, IdempotencyKey: newKey(), Cover: playv1.CoverDegree_COVER_DEGREE_HALF})))
		}},
		{"move", func() { d.w.placeForced(m, enc, placement{d.shown, 21, 1}) }},
		{"remove", func() {
			must(m.combat.RemoveCombatant(ctx, rq(&playv1.RemoveCombatantRequest{CampaignId: campaign, EncounterId: enc, CombatantId: added[1], IdempotencyKey: newKey()})))
		}},
	}
	for _, row := range rows {
		d.mustNotSee(t, append(slices.Clone(added), d.shown, d.hidden)...)
		before := d.revisions(t)
		row.call()
		if after := d.revisions(t); after != before {
			t.Errorf("%s: the revision of Ana and Caio went from %v to %v", row.name, before, after)
		}
		d.mustNotSee(t, append(slices.Clone(added), d.shown, d.hidden)...)
	}
}

// darkBand hides the creature Ana sees, then shows it in a band with the dragon and more: Ana's revision after.
func darkBand(t *testing.T, near bool, more int32) (before, after int32) {
	t.Helper()
	d := newDarkTable(t)
	d.w.placeForced(d.w.master, d.encounter, placement{d.shown, 10, 5})
	d.setHiddenCall(t, true, d.shown)
	if near {
		d.w.placeForced(d.w.master, d.encounter, placement{d.hidden, 11, 7})
	}
	rest := d.addMonsters(t, true, 3)
	before = d.revisions(t)[0]
	d.setHiddenCall(t, false, "", append([]string{d.shown, d.hidden}, rest[:more]...)...)
	return before, d.revisions(t)[0]
}

// TestRN10_ABandRaisesTheRevisionByWhatAppears compares two fights that differ in what was shown out of sight, and one
// where two creatures appear.
func TestRN10_ABandRaisesTheRevisionByWhatAppears(t *testing.T) {
	few0, few := darkBand(t, false, 0)
	many0, many := darkBand(t, false, 3)
	if few != many || few-few0 != 1 || many-many0 != 1 {
		t.Errorf("one creature appears: the revision went from %d to %d and from %d to %d", few0, few, many0, many)
	}
	if before, after := darkBand(t, true, 3); after-before != 2 {
		t.Errorf("two creatures appear: the revision went from %d to %d", before, after)
	}
}

// TestRN10_TheRevisionStaysForAHiddenCreature hides a creature that is hidden already, on a square Ana sees.
func TestRN10_TheRevisionStaysForAHiddenCreature(t *testing.T) {
	d := newDarkTable(t)
	d.w.placeForced(d.w.master, d.encounter, placement{d.hidden, 11, 5})
	before := d.revisions(t)
	d.setHiddenCall(t, true, d.hidden)
	if after := d.revisions(t); after != before {
		t.Errorf("the revision of Ana and Caio went from %v to %v", before, after)
	}
}

// TestRN10_TheRevisionCountsAHideInSight hides, by the row's button and in a band, a creature that Ana sees and Caio does not:
// it counts for her, once, and for nobody else. Shown again, the same.
func TestRN10_TheRevisionCountsAHideInSight(t *testing.T) {
	d := newDarkTable(t)
	d.w.placeForced(d.w.master, d.encounter, placement{d.shown, 10, 5})
	rest := append(d.addMonsters(t, false, 2), d.hidden)
	d.setHiddenCall(t, false, d.hidden)
	sees := func(p *person) bool {
		return slices.ContainsFunc(p.currentEncounter(d.w).GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == d.shown })
	}
	for _, step := range []struct {
		name   string
		hidden bool
		band   []string
	}{{"its button hides it", true, nil}, {"its button shows it", false, nil}, {"a band hides it", true, rest}, {"a band shows it", false, rest}} {
		if ana, caio := sees(d.w.ana), sees(d.w.caio); ana != step.hidden || caio {
			t.Fatalf("%s: Ana sees it = %t and Caio = %t before", step.name, ana, caio)
		}
		before := d.revisions(t)
		if step.band == nil {
			d.setHiddenCall(t, step.hidden, d.shown)
		} else {
			d.setHiddenCall(t, step.hidden, "", append([]string{d.shown}, step.band...)...)
		}
		if after := d.revisions(t); after != [2]int32{before[0] + 1, before[1]} {
			t.Errorf("%s: the revision of Ana and Caio went from %v to %v, want Ana's up by one", step.name, before, after)
		}
	}
}

// TestRN10_TheRevisionOfARemovalBeforeTheFight takes out, before the combat begins, a creature no player sees and then one that
// Ana sees.
func TestRN10_TheRevisionOfARemovalBeforeTheFight(t *testing.T) {
	d := newDarkTable(t)
	npc, _ := d.w.npc("dark-setup", &charactersv1.BasicSheet{HitPointsMax: 10, ArmorClass: 12, SpeedFt: 30})
	must(d.w.master.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: d.w.campaign, EncounterId: d.encounter, IdempotencyKey: newKey()})))
	d.encounter = must(d.w.master.combat.StartEncounter(t.Context(), rq(&playv1.StartEncounterRequest{
		CampaignId: d.w.campaign, IdempotencyKey: newKey(), Name: "Emboscada", MonsterHitPoints: playv1.MonsterHitPoints_MONSTER_HIT_POINTS_ROLLED,
		Participants: []*playv1.Participant{{CharacterId: npc.GetId()}}, Monsters: []*playv1.MonsterGroup{{CreatureKey: "monster:giant-bat", Count: 2, Name: "Vulto", Hidden: new(false)}},
	}))).GetEncounter().GetId()
	var ids []string
	for _, c := range d.w.master.currentEncounter(d.w).GetCombatants() {
		if strings.HasPrefix(c.GetLabel(), "Vulto") {
			ids = append(ids, c.GetId())
		}
	}
	d.w.placeForced(d.w.master, d.encounter, placement{ids[0], 22, 2}, placement{ids[1], 10, 5})
	for i, want := range []int32{0, 1} {
		before := d.revisions(t)
		must(d.w.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{CampaignId: d.w.campaign, EncounterId: d.encounter, CombatantId: ids[i], IdempotencyKey: newKey()})))
		if after := d.revisions(t); after != [2]int32{before[0] + want, before[1]} {
			t.Errorf("removal %d: the revision of Ana and Caio went from %v to %v, want Ana's up by %d", i, before, after, want)
		}
	}
}

// TestRN10_TheRevisionAfterTheStart is the same whatever the start hides.
func TestRN10_TheRevisionAfterTheStart(t *testing.T) {
	d := newDarkTable(t)
	npc, _ := d.w.npc("dark-start", &charactersv1.BasicSheet{HitPointsMax: 10, ArmorClass: 12, SpeedFt: 30})
	start := func(count int32) int32 {
		must(d.w.master.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: d.w.campaign, EncounterId: d.encounter, IdempotencyKey: newKey()})))
		req := &playv1.StartEncounterRequest{
			CampaignId: d.w.campaign, IdempotencyKey: newKey(), Name: "Emboscada", MonsterHitPoints: playv1.MonsterHitPoints_MONSTER_HIT_POINTS_ROLLED,
			Participants: []*playv1.Participant{{CharacterId: npc.GetId()}},
		}
		if count > 0 {
			req.Monsters = []*playv1.MonsterGroup{{CreatureKey: "monster:adult-blue-dragon", Count: count, Name: "Vulto", Hidden: new(true)}}
		}
		d.encounter = must(d.w.master.combat.StartEncounter(t.Context(), rq(req))).GetEncounter().GetId()
		return d.revisions(t)[0]
	}
	if none, one, many := start(0), start(1), start(36); none != one || one != many {
		t.Errorf("Ana's revision after the start = %d, %d and %d, want the same", none, one, many)
	}
}

// TestRN10_AHideOutOfSightTakesTheHeldLine: a player who holds a line of a creature that left their sight is sent the whole
// log when it is hidden, since that read has the line no more.
func TestRN10_AHideOutOfSightTakesTheHeldLine(t *testing.T) {
	d := newDarkTable(t)
	d.w.placeForced(d.w.master, d.encounter, placement{d.shown, 10, 5})
	must(d.w.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: d.w.campaign, EncounterId: d.encounter, CombatantId: d.shown, IdempotencyKey: newKey(), Conditions: &playv1.ConditionList{Keys: []string{"condition:prone"}},
	})))
	d.w.placeForced(d.w.master, d.encounter, placement{d.shown, 22, 2})
	d.w.encounter = d.read()
	held := d.w.seqLog(d.w.ana, 0).GetLastSeq()
	d.setHiddenCall(t, true, d.shown)
	if !d.w.seqLog(d.w.ana, held).GetFull() {
		t.Error("Ana's answer is not the whole log")
	}
}
