package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// #1261: the master's stat block action past the distance its text gives is warned. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// creatureOnMap puts a creature named name, on turn, at (1,5) of a map of 30 columns, and Brisa on column toCol of the same row.
func creatureOnMap(t *testing.T, key, name string, toCol int32) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newCastingParty(t)
	a.useFlatMap(t, 30)
	e := a.monsterSetup(t, false)
	a.h.roller.queue(20)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = key, 1, name, new(false)
	})
	e = a.begin(t, a.get(t, a.master))
	a.stand(t, map[string][2]int32{name: {1, 5}, "Brisa": {toCol, 5}, "Toren": {3, 7}, "Pensantus": {3, 8}, "Goblin": {3, 2}})
	return a, a.passTo(t, e, name)
}

func TestIssue1261_AGlarePastItsDistanceIsWarned(t *testing.T) {
	t.Parallel()
	a, e := creatureOnMap(t, "monster:mummy", "Guardião", 21) // 100 ft
	a.wantWarnedUnspent(t, "Guardião", "Dreadful Glare at 100 ft", func() error {
		_, err := a.useAction(t, a.master, e, "Guardião", mummyGlare, []string{"Brisa"})
		return err
	})
}

func TestIssue1261_AGlareAtItsDistanceGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := creatureOnMap(t, "monster:mummy", "Guardião", 13) // 60 ft
	a.h.roller.queue(20)
	a.mustUseAction(t, a.master, e, "Guardião", mummyGlare, []string{"Brisa"})
}

func TestIssue1261_WithoutAMapAGlareGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:mummy", "Guardião")
	a.h.roller.queue(20)
	a.mustUseAction(t, a.master, e, "Guardião", mummyGlare, []string{"Brisa"})
}

func TestIssue1261_FrightfulPresenceTakesTheCreaturesInItsRadius(t *testing.T) {
	t.Parallel()
	a, e := creatureOnMap(t, "monster:adult-red-dragon", "Draco", 21)
	a.h.roller.queue(20, 20, 20, 20)
	res := a.mustUseAction(t, a.master, e, "Draco", frightful, nil)
	if hitOn(res, a.id(t, "Brisa")) == nil {
		t.Errorf("Frightful Presence = %v, want Brisa inside 120 ft", res.GetResult().GetTargets())
	}
}

func TestIssue1261_AnActionWithNoDistanceTakesAnyTargetWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := creatureOnMap(t, "monster:succubus-incubus", "Sombra", 21)
	a.h.roller.queue(20)
	a.mustUseAction(t, a.master, e, "Sombra", "monster:succubus-incubus#draining-kiss", []string{"Brisa"})
}
