package play

import (
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who reads which of the squares near a Flaming Sphere, and who is listed near it. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// Under the fog another player reads only the near squares they see now; the master and the caster's player read all.
func TestAnotherPlayerReadsTheNearSquaresTheySee(t *testing.T) {
	t.Parallel()
	f := newFogCaveWith(t, sphereCave(t))
	f.groupVision(t, false)
	c := f.cave
	c.zoneFight(t)
	c.castSphere(t, 2, 9, 7)
	f.paint(t, mapsv1.MapLayer_MAP_LAYER_WALL, 1, &mapsv1.MapSquare{Col: 11, Row: 8}) // between Pensantus and part of them
	all := corridorAround(9)
	seen := slices.DeleteFunc(slices.Clone(all), func(sq [2]int32) bool { return !f.seesSquare(t, c.ana, int(sq[0]), int(sq[1])) })
	if len(seen) == 0 || len(seen) == len(all) {
		t.Fatalf("Pensantus's player sees %v of %v, so the test proves nothing", seen, all)
	}
	for who, u := range map[string]*user{"master": c.master, "caio": c.caio} {
		if got := squareKeys(c.oneZone(t, u, flamingSphereKey).GetNearSquares()); !slices.Equal(got, all) {
			t.Errorf("%s reads near squares %v, want %v", who, got, all)
		}
	}
	if got := squareKeys(c.oneZone(t, c.ana, flamingSphereKey).GetNearSquares()); !slices.Equal(got, seen) {
		t.Errorf("another player reads near squares %v, want the seen ones %v", got, seen)
	}
}

// A creature behind the master's mark of total cover is near all the same, as the end of its turn asks it.
func TestThePreviewOfTheSphereListsANearCreatureBehindTotalCover(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.sphereFight(t)
	c.mark(t, "Goblin", playv1.CoverDegree_COVER_DEGREE_TOTAL)
	var got []string
	for _, tg := range c.mustPreviewSphere(t, c.caio, 13, 7).GetTargets() {
		got = append(got, tg.GetCombatantId())
	}
	c.wantIDs(t, "targets", got, "Goblin")
}
