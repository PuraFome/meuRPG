package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The concentration that being put to sleep ends (RN-10): a creature hidden from the players, and one a player does not see
// in the fog, leaves that player no line, no field and no hint of it. Whoever sees it reads that a concentration ended;
// which spell it was goes to the master and to the creature's owner alone, and no player owns this creature.

// sleepingSpell is the spell the creature concentrates on: nothing else in the world names it.
const sleepingSpell = "spell:enlarge-reduce"

// sleepRoads are the two ways the master puts a creature to sleep: the conditions, whose own line says the end, and an
// effect, which says it with a line apart.
var sleepRoads = map[string]func(w *world, id string){
	"the conditions": func(w *world, id string) {
		must(w.master.combat.SetCombatantConditions(w.t.Context(), rq(&playv1.SetCombatantConditionsRequest{
			CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: id, IdempotencyKey: newKey(),
			Conditions: &playv1.ConditionList{Keys: []string{"condition:unconscious"}},
		})))
	},
	"an effect": func(w *world, id string) {
		must(w.master.lasting.AddLastingEffect(w.t.Context(), rq(&playv1.AddLastingEffectRequest{
			CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: "condition:unconscious",
			TargetIds: []string{id},
		})))
	},
}

func TestRN10_AConcentrationEndedBySleepTellsOnlyWhoSeesTheCreature(t *testing.T) {
	for road, sleep := range sleepRoads {
		for name, hidden := range map[string]bool{"a hidden creature": true, "a creature out of Ana's sight": false} {
			t.Run(name+", "+road, func(t *testing.T) { checkSleepingConcentrator(t, hidden, sleep) })
		}
	}
}

func checkSleepingConcentrator(t *testing.T, hidden bool, sleep func(w *world, id string)) {
	t.Helper()
	w := newWorld(t)
	w.ownEyes()
	npc := w.combatant(w.seenNPC)
	w.setHidden(npc, false)
	w.placeForced(w.master, w.encounter.GetId(), placement{w.combatant(w.pens).GetId(), 5, 8}, placement{w.combatant(w.toren).GetId(), 9, 11},
		placement{npc.GetId(), outOfSight[0], outOfSight[1]})
	players, readers := []*person{w.ana, w.caio}, []*person{w.caio}
	if hidden {
		w.setHidden(npc, true)
		readers = nil
	} else { // from the room Caio sees the square it moved to, and Ana does not: the world's readers were the first squares'
		w.secrets.allowNeedle(npc.GetLabel(), w.caio)
		w.secrets.allowNeedle(npc.GetId(), w.caio)
	}
	if _, err := w.pool.Exec(t.Context(), `UPDATE combatants SET concentration_spell = $2 WHERE id = $1`, npc.GetId(), sleepingSpell); err != nil {
		t.Fatalf("make the creature concentrate: %v", err)
	}
	w.secrets.add(&canary{needle: sleepingSpell, kind: "ended-concentration"})

	ana := w.watchStream(w.ana)
	w.settle(ana)
	n := ana.count()
	sleep(w, npc.GetId())
	w.settle(ana)
	if slices.ContainsFunc(ana.since(n), func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetCombatLogChanged() != nil }) {
		t.Error("Ana is told that the log changed")
	}
	checkProneReadings(w, npc.GetId(), players, readers)
	for _, p := range append([]*person{w.master}, players...) {
		checkEndedReading(w, p, p == w.master || slices.Contains(readers, p))
		if p == w.master {
			continue
		}
		for _, r := range w.reads(p) {
			for _, f := range w.inspect(p, r, nil) {
				t.Errorf("%s: %s", p.name, f)
			}
		}
	}
}

// checkEndedReading has the person read one line that says a concentration ended when told, and none otherwise. The
// spell's key comes with that line to the master alone, and with no other line to anyone.
func checkEndedReading(w *world, p *person, told bool) {
	w.t.Helper()
	wantLines, wantKey := 0, ""
	if told {
		wantLines = 1
	}
	if p == w.master {
		wantKey = sleepingSpell
	}
	lines := 0
	for _, e := range w.logOfPerson(p) {
		key := ""
		if e.GetConcentrationEnded() {
			lines, key = lines+1, wantKey
		}
		if got := e.GetConcentrationEndedKey(); got != key {
			w.t.Errorf("%s reads the ended spell %q, want %q", p.name, got, key)
		}
	}
	if lines != wantLines {
		w.t.Errorf("%s reads %d lines that a concentration ended, want %d", p.name, lines, wantLines)
	}
}

// checkProneReadings has the master and each player read the Prone the sleep brought only when they see the creature.
func checkProneReadings(w *world, npcID string, players, readers []*person) {
	w.t.Helper()
	for _, p := range append([]*person{w.master}, players...) {
		prone := slices.ContainsFunc(w.encounterOf(p).GetCombatants(), func(c *playv1.Combatant) bool {
			return c.GetId() == npcID && slices.Contains(c.GetConditions(), "condition:prone")
		})
		if want := p == w.master || slices.Contains(readers, p); prone != want {
			w.t.Errorf("%s reads that the creature is prone = %v, want %v", p.name, prone, want)
		}
	}
}
