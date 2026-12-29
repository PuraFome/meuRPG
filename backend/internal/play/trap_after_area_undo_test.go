package play

import (
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
)

// A trap lands on the combatants as the walk and its areas left them (RN-37). This test needs the database
// (MEURPG_TEST_DATABASE_URL).

// One walk, an area and a pit that hurt the same creature: both damages count, the first "Desfazer" gives back the pit's
// alone, and the second, never refused, the area's.
func TestATrapHurtsACreatureAsTheAreasOfTheWalkLeftIt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		hurt       string
		area, trap int32
		walk       func(t *testing.T) (*cave, func())
		rolls      []int
	}{
		"a creature beside the way": {hurt: "Ogro", area: 12, trap: 3, rolls: []int{5, 4, 4, 4, 3, 3}, walk: func(t *testing.T) (*cave, func()) {
			t.Helper()
			c := zoneCave(t)
			newTrapRigOn(t, c).trap(t, "Fosso", 9, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc, s.AreaSize = 25, 4 }) // columns 8 to 11
			c.zoneFight(t)
			c.mustMove(t, c.master, "Pensantus", 14, 7)
			c.mustMove(t, c.master, "Ogro", 11, 7) // outside the aura at (5,7), inside the one at (8,7) and in the pit's area
			c.castSpiritGuardians(t, 3)
			return c, func() { c.walk(t, c.caio, "Toren", 10, 7) }
		}},
		"the mover itself": {hurt: cannonName, area: 6, trap: 3, rolls: []int{5, 3, 3, 3}, walk: func(t *testing.T) (*cave, func()) {
			t.Helper()
			f := newCannoneers(t)
			c := caveAround(t, f.armed)
			newTrapRigOn(t, c).trap(t, "Fosso", 12, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc = 25 })
			f.summonBefore(t)
			p := f.cannonPlan(false)
			p.at = map[string][2]int32{cannonOwner: {5, 7}, "Sálvia": {3, 7}, "Toren": {15, 7}, "Goblin": {20, 7}}
			f.start(t, p)
			f.putCannon(t, 7, 7)
			f.turnOf(t, "Toren")
			c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(10, 7), nil)
			f.turnOf(t, cannonOwner)
			return c, func() { c.walk(t, c.ana, cannonName, 12, 7) }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, walk := tc.walk(t)
			whole, _, _ := c.hp(t, tc.hurt)
			wantHP := func(when string, want int32) {
				t.Helper()
				if got, _, _ := c.hp(t, tc.hurt); got != want {
					t.Errorf("%s %s has %d hit points, want %d", when, tc.hurt, got, want)
				}
			}
			c.h.roller.queue(tc.rolls...)
			walk()
			wantHP("after the walk", whole-tc.area-tc.trap)
			c.undoLast(t)
			wantHP("after the trap's undo", whole-tc.area)
			c.undoLast(t)
			wantHP("after the walk's undo", whole)
		})
	}
}
