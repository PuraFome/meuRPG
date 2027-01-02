package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The word of who is at 0 hit points in every list of targets (#2032, #1939). These tests need the database.

// listedByKind are the targets of each list of the options, by the field that holds them.
func listedByKind(res *playv1.GetTurnOptionsResponse) map[string][]*playv1.TargetInReach {
	out := map[string][]*playv1.TargetInReach{}
	for _, l := range res.GetAttackTargets() {
		out["attack"] = append(out["attack"], l.GetTargets()...)
	}
	for _, l := range res.GetSpellTargets() {
		out["spell"] = append(out["spell"], l.GetTargets()...)
	}
	for _, l := range res.GetCreatureActionTargets() {
		out["creature action"] = append(out["creature action"], l.GetTargets()...)
	}
	for kind, lists := range map[string][]*playv1.ResourceTargets{"resource": res.GetResourceTargets(), "feature": res.GetFeatureTargets()} {
		for _, l := range lists {
			for _, tg := range l.GetTargets() {
				out[kind] = append(out[kind], tg.GetTarget())
			}
		}
	}
	return out
}

// targetRead is one combatant's options as a user reads them.
type targetRead struct {
	u   *user
	who string
}

// nameOf names a user of the table.
func (a *armed) nameOf(u *user) string {
	return map[*user]string{a.master: "the master", a.ana: "Ana", a.caio: "Caio", a.bia: "Bia"}[u]
}

// wantWordsOfTheOrder checks that every listed target has the word the reader reads in the order, and answers the kinds of
// list that name the victim.
func (a *armed) wantWordsOfTheOrder(t *testing.T, e *playv1.Encounter, victim string, reads []targetRead) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	id := a.id(t, victim)
	for _, r := range reads {
		order := map[string]playv1.CombatantState{}
		for _, c := range a.get(t, r.u).GetCombatants() {
			order[c.GetId()] = c.GetState()
		}
		for kind, list := range listedByKind(a.mustOptions(t, r.u, e, r.who)) {
			for _, tg := range list {
				seen[kind] = seen[kind] || tg.GetCombatantId() == id
				if tg.GetState() != order[tg.GetCombatantId()] {
					t.Errorf("%s reads %s in the %s list of %s as %v, and in the order as %v", a.nameOf(r.u), tg.GetLabel(), kind, r.who, tg.GetState(), order[tg.GetCombatantId()])
				}
			}
		}
	}
	return seen
}

// wantWordOf checks what the master and a player read of the victim in the order.
func (a *armed) wantWordOf(t *testing.T, victim string, master, player playv1.CombatantState) {
	t.Helper()
	for u, want := range map[*user]playv1.CombatantState{a.master: master, a.ana: player} {
		if got := byLabel(t, a.get(t, u), victim).GetState(); got != want {
			t.Errorf("%s reads %s as %v, want %v", a.nameOf(u), victim, got, want)
		}
	}
}

func (a *armed) dropTo(t *testing.T, label string, successes, failures int32) {
	t.Helper()
	a.execSQL(t, `UPDATE combatants SET death_successes = $2, death_failures = $3 WHERE id = $1`, a.id(t, label), successes, failures)
}

func wantNamedIn(t *testing.T, seen map[string]bool, kinds ...string) {
	t.Helper()
	for _, k := range kinds {
		if !seen[k] {
			t.Errorf("no %s list names the one at 0 hit points: %v", k, seen)
		}
	}
}

type downCase struct {
	successes, failures int32
	master, player      playv1.CombatantState
}

var downCases = map[string]downCase{
	"down":           {0, 0, playv1.CombatantState_COMBATANT_STATE_DOWN, playv1.CombatantState_COMBATANT_STATE_DOWN},
	"stable":         {3, 0, playv1.CombatantState_COMBATANT_STATE_STABLE, playv1.CombatantState_COMBATANT_STATE_STABLE},
	"three failures": {0, 3, playv1.CombatantState_COMBATANT_STATE_DYING, playv1.CombatantState_COMBATANT_STATE_DOWN},
}

func TestIssue2032_TheAttackAndSpellListsSayTheWordOfTheOrder(t *testing.T) {
	t.Parallel()
	for name, c := range downCases {
		for table, hidden := range map[string]bool{"saves shown": false, "saves hidden": true} {
			t.Run(name+", "+table, func(t *testing.T) {
				t.Parallel()
				a := newCasters(t)
				e := a.theatreCasters(t, 1)
				if hidden {
					a.setRules(t, hiddenDeath)
				}
				a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", magicMissileSpell, 1, "Goblin"))
				a.mustEndTurn(t, a.ana, e) // the held spell is listed off the turn
				a.correct(t, a.toren, hpIs(0))
				a.dropTo(t, "Toren", c.successes, c.failures)
				a.wantWordOf(t, "Toren", c.master, c.player)
				seen := a.wantWordsOfTheOrder(t, e, "Toren", []targetRead{
					{a.master, "Pensantus"}, {a.master, "Brisa"}, {a.master, "Goblin"}, {a.ana, "Pensantus"}, {a.bia, "Brisa"}, {a.caio, "Toren"},
				})
				wantNamedIn(t, seen, "attack", "spell")
			})
		}
	}
}

func TestIssue1939_TheResourceListsSayTheWordOfTheOrder(t *testing.T) {
	t.Parallel()
	for name, c := range downCases {
		for table, hidden := range map[string]bool{"saves shown": false, "saves hidden": true} {
			t.Run(name+", "+table, func(t *testing.T) {
				t.Parallel()
				a := newResourceTable(t)
				e := a.resourceFight(t)
				if hidden {
					a.setRules(t, hiddenDeath)
				}
				a.correct(t, a.pens, hpIs(0))
				a.dropTo(t, "Nael", c.successes, c.failures)
				a.wantWordOf(t, "Nael", c.master, c.player)
				seen := a.wantWordsOfTheOrder(t, e, "Nael", []targetRead{{a.master, "Tavo"}, {a.caio, "Tavo"}, {a.master, "Orla"}, {a.bia, "Orla"}})
				wantNamedIn(t, seen, "attack", "resource")
			})
		}
	}
}

func TestIssue1939_TheFeatureListsSayTheWordOfTheOrder(t *testing.T) {
	t.Parallel()
	for name, c := range downCases {
		if c.failures > 0 {
			continue // a feature's list has nobody with three failures, as before (outOfTheFight)
		}
		for table, hidden := range map[string]bool{"saves shown": false, "saves hidden": true} {
			t.Run(name+", "+table, func(t *testing.T) {
				t.Parallel()
				m := newFeatureTable(t)
				e := m.fight(t)
				if hidden {
					m.setRules(t, hiddenDeath)
				}
				m.correct(t, m.toren, hpIs(0))
				m.dropTo(t, "Toren", c.successes, c.failures)
				m.wantWordOf(t, "Toren", c.master, c.player)
				seen := m.wantWordsOfTheOrder(t, e, "Toren", []targetRead{{m.master, "Pensantus"}, {m.ana, "Pensantus"}})
				wantNamedIn(t, seen, "feature")
			})
		}
	}
}

func TestIssue2032_TheCreatureActionListsSayTheWordOfTheOrder(t *testing.T) {
	t.Parallel()
	a, e := creatureOnMap(t, "monster:mummy", "Guardião", 13)
	a.correct(t, a.toren, hpIs(0))
	seen := a.wantWordsOfTheOrder(t, e, "Toren", []targetRead{{a.master, "Guardião"}})
	wantNamedIn(t, seen, "creature action")
	// The glare asks a save: the party comes before the goblin, which is on the mummy's side (#2050).
	var glare []string
	for _, l := range a.mustOptions(t, a.master, e, "Guardião").GetCreatureActionTargets() {
		if l.GetActionKey() == mummyGlare {
			for _, tg := range l.GetTargets() {
				glare = append(glare, tg.GetLabel())
			}
		}
	}
	if len(glare) < 2 || glare[len(glare)-1] != "Goblin" {
		t.Errorf("the glare's list = %v, want the party first and the goblin last", glare)
	}
}

// playerOptionsWorld is what each player reads of their options, with or without a hidden captain in the fight, and
// with Toren at 0 hit points.
func playerOptionsWorld(t *testing.T, hiddenCaptain bool) []string {
	t.Helper()
	a := newCasters(t)
	npcs := []*playv1.Participant{{CharacterId: a.goblin.GetId()}}
	rolls := []int{2}
	if hiddenCaptain {
		hidden := true
		npcs = append(npcs, &playv1.Participant{CharacterId: a.capitao.GetId(), Hidden: &hidden})
		rolls = append(rolls, 1)
	}
	e := a.start(t, plan{
		npcs: npcs, npcRolls: rolls, reveal: []string{"Goblin"}, theatre: true,
		players: map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 10},
	})
	a.correct(t, a.toren, hpIs(0))
	var out []string
	for _, r := range []targetRead{{a.ana, "Pensantus"}, {a.caio, "Toren"}, {a.bia, "Brisa"}} {
		out = append(out, jsonOfMessage(a.mustOptions(t, r.u, e, r.who), labelsOf(a.get(t, a.master))))
	}
	return out
}

func TestTheOptionsOfAPlayerReadAlikeWithAHiddenCreature(t *testing.T) {
	t.Parallel()
	with, without := playerOptionsWorld(t, true), playerOptionsWorld(t, false)
	if !slices.Equal(with, without) {
		t.Errorf("the players' options differ:\n with    %v\n without %v", with, without)
	}
}
