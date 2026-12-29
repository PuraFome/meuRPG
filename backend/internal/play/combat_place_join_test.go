package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A master's creature that comes into a running fight on a map takes a square, as at the start (#1904, RN-19).
// These tests need the database.

// newcomers are the combatants of after that before does not have.
func newcomers(before, after *playv1.Encounter) []*playv1.Combatant {
	return slices.DeleteFunc(slices.Clone(after.GetCombatants()), func(c *playv1.Combatant) bool {
		return slices.ContainsFunc(before.GetCombatants(), func(o *playv1.Combatant) bool { return o.GetId() == c.GetId() })
	})
}

// wantApart fails unless the combatant has a square at least 3 from every player's character that has one.
func wantApart(t *testing.T, e *playv1.Encounter, c *playv1.Combatant) {
	t.Helper()
	if !c.GetPlaced() {
		t.Errorf("%s has no square", c.GetLabel())
		return
	}
	at := func(o *playv1.Combatant) grid.Space {
		return grid.Space{At: grid.Square{Col: int(o.GetCol()), Row: int(o.GetRow())}, Side: 1}
	}
	for _, o := range e.GetCombatants() {
		if o.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER && o.GetPlaced() && grid.SpaceRangeSquares(at(o), at(c)) < 3 {
			t.Errorf("%s at (%d, %d) is within 2 squares of %s", c.GetLabel(), c.GetCol(), c.GetRow(), o.GetLabel())
		}
	}
}

func TestJoinARunningFightACreatureTakesASquareAwayFromThePlayers(t *testing.T) {
	t.Parallel()
	for name, add := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter){
		"AddCombatants": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustJoinLate(t, e, a.capitao)
		},
		"AddMonsters": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustAddMonsters(t, e, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			e := a.lateParty(t)
			before := a.get(t, a.master)
			add(t, a, e)
			after := a.get(t, a.master)
			added := newcomers(before, after)
			if len(added) == 0 {
				t.Fatal("nobody came in")
			}
			taken := map[[2]int32]bool{}
			for _, c := range after.GetCombatants() {
				if c.GetPlaced() && taken[[2]int32{c.GetCol(), c.GetRow()}] {
					t.Errorf("%s shares its square", c.GetLabel())
				}
				taken[[2]int32{c.GetCol(), c.GetRow()}] = true
			}
			for _, c := range added {
				wantApart(t, after, c)
			}
		})
	}
}

// Its own token still wins, even beside a player's character; a player's character without a token stays off the map.
func TestJoinARunningFightTheTokenWinsAndAPlayerStaysOff(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.placeTokenOn(a.capitao.GetId(), 3, 4)
	a.mustJoinLate(t, e, a.capitao, a.bri)
	got := a.get(t, a.master)
	if c := byLabel(t, got, "Capitão Goblin"); !c.GetPlaced() || c.GetCol() != 3 || c.GetRow() != 4 {
		t.Errorf("the captain placed %v at (%d, %d), want its token's (3, 4)", c.GetPlaced(), c.GetCol(), c.GetRow())
	}
	if c := byLabel(t, got, "Brisa"); c.GetPlaced() {
		t.Errorf("Brisa placed at (%d, %d), want off the map", c.GetCol(), c.GetRow())
	}
}

// A map with no room leaves the creature without a square: it has no target in any list and
// its attacks are off.
func TestJoinARunningFightAFullMapLeavesNoSquareAndNoTargets(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateFight(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 18, "Pensantus": 3, "Brisa": 8},
		reveal:  []string{"Goblin"},
		at:      map[string][2]int32{"Toren": {0, 0}, "Goblin": {1, 0}, "Pensantus": {2, 0}, "Brisa": {3, 0}},
	})
	a.execSQL(t, `UPDATE encounters SET grid_columns = 4, grid_rows = 1 WHERE id = $1`, e.GetId())
	druid := a.master.npcCaster(t, a.campaignID, "Druida")
	before := a.get(t, a.master)
	a.h.roller.queue(19, 18, 17)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.Count = 1 })
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count = "monster:mummy", 1 })
	a.mustJoinLate(t, e, druid)
	added := newcomers(before, a.get(t, a.master))
	if len(added) != 3 || slices.ContainsFunc(added, (*playv1.Combatant).GetPlaced) {
		t.Fatalf("came in = %v, want three without a square", added)
	}
	var attacks, actions, spells int
	for _, c := range added {
		a.passTo(t, e, c.GetLabel())
		res := a.mustOptions(t, a.master, e, c.GetLabel())
		attacks += wantAttacksOff(t, c.GetLabel(), res)
		actions += len(res.GetCreatureActionTargets())
		spells += len(res.GetSpellTargets())
		wantNoTargets(t, c.GetLabel(), res)
	}
	if attacks == 0 || actions == 0 || spells == 0 {
		t.Fatalf("checked %d attacks, %d actions and %d spells, want some of each", attacks, actions, spells)
	}
}

// wantAttacksOff checks that every attack is off for having nobody to choose, and says how many there are.
func wantAttacksOff(t *testing.T, label string, res *playv1.GetTurnOptionsResponse) int {
	t.Helper()
	attacks := res.GetOptions().GetAttacks()
	for _, o := range attacks {
		if o.GetEnabled() || o.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_NO_VALID_TARGET {
			t.Errorf("%s, attack %s: enabled %v, reason %v; want off with NO_VALID_TARGET", label, o.GetAttack().GetKey(), o.GetEnabled(), o.GetReason())
		}
	}
	return len(attacks)
}

// wantNoTargets checks that the lists of the attacks, of the creature's actions and of the spells hold nobody.
func wantNoTargets(t *testing.T, label string, res *playv1.GetTurnOptionsResponse) {
	t.Helper()
	listed := map[string]int{}
	for _, l := range res.GetAttackTargets() {
		listed[l.GetAttackKey()] = len(l.GetTargets())
	}
	for _, l := range res.GetCreatureActionTargets() {
		listed[l.GetActionKey()] = len(l.GetTargets())
	}
	for _, l := range res.GetSpellTargets() {
		listed[l.GetSpellKey()] = len(l.GetTargets())
	}
	for key, n := range listed {
		if n != 0 {
			t.Errorf("%s, targets of %s = %d, want none", label, key, n)
		}
	}
}

func TestJoinARunningFightWithoutAMapGivesNoSquare(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateFight(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 18}, theatre: true,
	})
	before := a.get(t, a.master)
	a.mustAddMonsters(t, e, nil)
	for _, c := range newcomers(before, a.get(t, a.master)) {
		if c.GetPlaced() {
			t.Errorf("%s has a square in a fight without a map", c.GetLabel())
		}
	}
}

// The undo of an entry takes the creature that joined with a square, and its square, back.
func TestUndoOfAJoinWithASquarePutsEverythingBack(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateFight(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 18},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}},
	})
	w := newUndoWatch(t, a)
	w.run(t, "a creature that joined with a square", nil, func() {
		a.mustJoinLate(t, e, a.bri, a.capitao)
		got := a.get(t, a.master)
		wantApart(t, got, byLabel(t, got, "Capitão Goblin"))
	})
}
