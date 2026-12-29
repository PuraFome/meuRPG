package leaktest

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The line of an area's end is judged by its owner (RN-10): with the owner hidden or out of the combat, the players read
// what they read of an area that ended with its owner already hidden, and the master's line is marked hidden.

// areaOwner is an NPC wizard with the two concentration areas of the rows, its turns in a fixed order.
var areaOwner = &hiddenCaster{level: 5, spells: []string{"spell:fog-cloud", "spell:web"}, fixedOrder: true}

// The areas stand south of every combatant, so none hides the owner from a player.
const endLineCol, endLineRow = 9, 13

// areaEnd is one way an area ends: prepare leaves the table one call from the end, and end makes that call.
type areaEnd struct {
	name    string
	prepare func(z *zoneTable, zoneID string)
	end     func(z *zoneTable, zoneID string)
}

var areaEnds = []areaEnd{
	{"the concentration", func(*zoneTable, string) {}, func(z *zoneTable, _ string) {
		must(z.master.combat.SetCombatantConditions(z.t.Context(), rq(&playv1.SetCombatantConditionsRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.casterC, EndConcentration: true, IdempotencyKey: newKey(),
		})))
	}},
	{"another spell", func(z *zoneTable, _ string) {
		z.untilTurn(z.foeC)
		z.untilTurn(z.casterC)
	}, func(z *zoneTable, _ string) {
		z.cast(z.master, z.casterC, "spell:web", 2, endLineCol, endLineRow)
	}},
	{"the time", func(z *zoneTable, zoneID string) {
		if _, err := z.pool.Exec(z.t.Context(), `UPDATE spell_zones SET ends_round = 2 WHERE id = $1`, zoneID); err != nil {
			z.t.Fatalf("set the area's last round: %v", err)
		}
		z.untilTurn(z.warlockC)
	}, func(z *zoneTable, _ string) { z.untilTurn(z.casterC) }},
	{"the master", func(*zoneTable, string) {}, func(z *zoneTable, zoneID string) { z.endArea(z.enc.GetId(), zoneID) }},
}

func TestRN10_TheLineOfAnAreasEndIsJudgedByItsOwner(t *testing.T) {
	for _, e := range areaEnds {
		t.Run(e.name, func(t *testing.T) {
			hidden, removed := areaEndReads(t, e, false)
			wantHidden, wantRemoved := areaEndReads(t, e, true)
			wantAreaReads(t, "the owner hidden", hidden, wantHidden)
			wantAreaReads(t, "the owner removed", removed, wantRemoved)
		})
	}
}

func wantAreaReads(t *testing.T, row string, got, want map[string]string) {
	t.Helper()
	for reader, w := range want {
		if got[reader] != w {
			t.Errorf("%s: %s reads\n%s\nwant\n%s", row, reader, got[reader], w)
		}
	}
}

// areaEndReads ends the owner's cloud, with the owner hidden before the end or after it, and answers what the players
// read with the owner hidden and, after the master shows it again, with the owner removed.
func areaEndReads(t *testing.T, e areaEnd, hiddenFirst bool) (hidden, removed map[string]string) {
	t.Helper()
	z := newZoneTableOf(t, areaOwner)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	z.setHidden(z.casterC, false)
	z.untilTurn(z.casterC)
	zoneID := z.cast(z.master, z.casterC, "spell:fog-cloud", 1, endLineCol, endLineRow).GetEncounter().GetZones()[0].GetId()
	e.prepare(z, zoneID)
	since := map[*person]int64{}
	for _, p := range []*person{z.ana, z.caio} {
		since[p] = z.combatLog(p, 0).GetLastSeq()
	}
	needles := []string{z.casterName, z.caster.GetId(), z.casterC, zoneID}
	if hiddenFirst {
		z.setHidden(z.casterC, true)
		e.end(z, zoneID)
	} else {
		e.end(z, zoneID)
		z.wantEndLineNamed()
		z.setHidden(z.casterC, true)
	}
	z.wantEndLineMarkedHidden("hidden")
	hidden = z.areaReads(since, needles)
	z.setHidden(z.casterC, false)
	must(z.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.casterC, IdempotencyKey: newKey(),
	})))
	z.wantEndLineMarkedHidden("removed")
	return hidden, z.areaReads(since, needles, z.casterName)
}

func (z *zoneTable) setHidden(combatantID string, hidden bool) {
	must(z.master.combat.SetCombatantHidden(z.t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: combatantID, IdempotencyKey: newKey(), Hidden: hidden,
	})))
}

func (z *zoneTable) combatLog(p *person, sinceSeq int64) *playv1.ListCombatLogResponse {
	return must(p.combat.ListCombatLog(z.t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), SinceSeq: sinceSeq})))
}

// effectLines are the lines of an effect or of an area in the person's log.
func (z *zoneTable) effectLines(p *person) []*playv1.CombatLogEntry {
	var out []*playv1.CombatLogEntry
	for _, r := range z.combatLog(p, 0).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_EFFECT {
				out = append(out, en)
			}
		}
	}
	return out
}

// wantEndLineNamed is the positive control: each player reads the end's line with the owner's name.
func (z *zoneTable) wantEndLineNamed() {
	z.t.Helper()
	for _, p := range []*person{z.ana, z.caio} {
		if got := z.effectLines(p); len(got) != 1 || got[0].GetActorLabel() == "" || !strings.Contains(jsonOf(got[0]), z.casterName) {
			z.t.Fatalf("%s reads the lines %v, want the end's line with the owner's name", p.name, got)
		}
	}
}

func (z *zoneTable) wantEndLineMarkedHidden(row string) {
	z.t.Helper()
	if got := z.effectLines(z.master); len(got) != 1 || !got[0].GetHidden() {
		z.t.Errorf("with the owner %s, the master reads the lines %v, want one marked hidden", row, got)
	}
}

// areaReads are the whole log, the log since the number read before the end, and the table screen, with the ids, the
// times and the counters set aside. None of them holds a needle.
func (z *zoneTable) areaReads(since map[*person]int64, needles []string, left ...string) map[string]string {
	z.t.Helper()
	out := map[string]string{"the table screen": jsonOf(must(z.master.screen.GetTableScreen(z.t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign}))))}
	for _, p := range []*person{z.ana, z.caio} {
		for what, seq := range map[string]int64{"'s log": 0, "'s log since": since[p]} {
			log := z.combatLog(p, seq)
			for _, name := range left {
				takeOutLeft(z.t, p.name+what, log, name)
			}
			out[p.name+what] = jsonOf(log)
		}
	}
	symbols := strings.NewReplacer(z.wizardC, "<wizard>", z.warlockC, "<warlock>", z.foeC, "<foe>", z.casterC, "<owner>")
	for reader, text := range out {
		requireClean(z.t, reader, "after the end of the area", text, needles)
		out[reader] = normalizeRead(screenRevision.ReplaceAllString(effCounters.ReplaceAllString(symbols.Replace(text), ""), ""))
	}
	return out
}
