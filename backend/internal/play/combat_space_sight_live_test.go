package play

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The live move and the log line of a creature of 2 x 2 squares reach who sees any square of it, and nobody else (RN-10).
func TestRN10_SpaceAnOgresMoveAndLineReachWhoSeesAFarSquare(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.spaceFight(t)
	f.groupVision(t, false)
	f.aim(t, map[string][2]int32{
		"Goblin 1": {20, 2}, "Goblin 2": {21, 2}, "Goblin 3": {22, 2},
		"Brisa": {17, 3}, "Pensantus": {18, 3}, "Escudeiro": {19, 3}, "Toren": {12, 7},
	})
	col := f.firstColumnAtTheEdgeOfSight(t)
	players := map[string]*user{"caio": f.caio, "ana": f.ana, "bia": f.bia}
	lines := map[string]int{}
	for name, u := range players {
		lines[name] = strings.Count(f.logOf(t, u), "Ogro")
	}
	s := f.watchAll(t)
	f.mustMove(t, f.master, "Ogro", col, 7)
	sees := map[string]bool{}
	for name, u := range players {
		for _, sq := range [][2]int{{0, 7}, {1, 7}, {0, 8}, {1, 8}} {
			sees[name] = sees[name] || f.seesSquare(t, u, int(col)+sq[0], sq[1])
		}
		if got := strings.Count(f.logOf(t, u), "Ogro") > lines[name]; got != sees[name] {
			t.Errorf("%s reads the line of the ogre's move: %v, want %v", name, got, sees[name])
		}
	}
	if !sees["caio"] {
		t.Fatal("the fixture: Toren's player sees no square of the ogre")
	}
	const marker = 15
	f.markEnd(t, marker)
	ogre := f.id(t, "Ogro")
	for name, w := range map[string]*watcher{"master": s.master, "caio": s.caio, "ana": s.ana, "bia": s.bia} {
		heard := slices.ContainsFunc(f.collect(t, w, marker), movedOf(ogre))
		if want := name == "master" || sees[name]; heard != want {
			t.Errorf("%s hears the ogre's move: %v, want %v", name, heard, want)
		}
	}
}

func movedOf(id string) func(*playv1.WatchGameSessionResponse) bool {
	return func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetCombatantMoved().GetCombatantId() == id }
}
