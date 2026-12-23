package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A creature the terrain leaves less than its whole space (#973). The ogre starts on open floor and the wall is painted
// after: the next change of the combat works its space out again.

// squeezedCave is the cave fight with the ogre on (16, 2) and a wall on (17, 2) and (17, 3): it holds (16, 2) and (16, 3).
func squeezedCave(t *testing.T) (*cave, *playv1.Encounter) {
	t.Helper()
	c := newCave(t)
	e := c.spaceFight(t)
	c.passTo(t, e, "Pensantus")
	c.terrain.addWalls(grid.Square{Col: 17, Row: 2}, grid.Square{Col: 17, Row: 3})
	c.aim(t, map[string][2]int32{"Pensantus": {19, 2}})
	return c, e
}

// squeezedOn says the squares the combatant is told it holds are exactly want.
func squeezedOn(c *playv1.Combatant, want ...[2]int32) bool {
	got := c.GetSqueezedSquares()
	if !c.GetSqueezed() || len(got) != len(want) {
		return false
	}
	for i, sq := range want {
		if got[i].GetCol() != sq[0] || got[i].GetRow() != sq[1] {
			return false
		}
	}
	return true
}

func TestSqueezeAPaintedWallSqueezesTheOgre(t *testing.T) {
	t.Parallel()
	c, e := squeezedCave(t)
	for name, u := range map[string]*user{"master": c.master, "player": c.ana, "other player": c.caio} {
		ogre := c.who(t, u, "Ogro")
		if !squeezedOn(ogre, [2]int32{16, 2}, [2]int32{16, 3}) || ogre.GetSpaceSquares() != 2 {
			t.Errorf("%s reads squeezed %v %v of side %d", name, ogre.GetSqueezed(), ogre.GetSqueezedSquares(), ogre.GetSpaceSquares())
		}
		var labels []string
		for _, l := range ogre.GetEffectLabels() {
			if l.GetEffectId() == "squeezed" {
				labels = append(labels, l.GetTextPt())
			}
		}
		if len(labels) != 1 || labels[0] != "Espremido" {
			t.Errorf("%s reads the labels %v, want one Espremido", name, ogre.GetEffectLabels())
		}
	}
	if _, err := c.master.lasting.EndLastingEffect(t.Context(), connect.NewRequest(&playv1.EndLastingEffectRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), EffectId: "squeezed", Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS, IdempotencyKey: newKey(),
	})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("EndLastingEffect(squeezed) error = %v, want not found", err)
	}
}

func TestSqueezeMeasuresTheHeldSquares(t *testing.T) {
	t.Parallel()
	c, _ := squeezedCave(t)
	tg := c.coverOfFireBolt(t, "Ogro")
	if tg == nil || tg.GetDistanceFt() != 15 || tg.GetCover() != playv1.CoverDegree_COVER_DEGREE_TOTAL {
		t.Errorf("the ogre behind the wall = %v, want 15 ft and total cover", tg)
	}
}

func TestSqueezeAnUndoBringsItBack(t *testing.T) {
	t.Parallel()
	c, _ := squeezedCave(t)
	c.mustMove(t, c.master, "Ogro", 20, 2)
	if ogre := c.who(t, c.master, "Ogro"); ogre.GetSqueezed() || len(ogre.GetSqueezedSquares()) != 0 {
		t.Errorf("the ogre on open floor reads squeezed %v", ogre.GetSqueezedSquares())
	}
	c.undoLast(t)
	if ogre := c.who(t, c.master, "Ogro"); !squeezedOn(ogre, [2]int32{16, 2}, [2]int32{16, 3}) {
		t.Errorf("after the undo the ogre reads squeezed %v %v", ogre.GetSqueezed(), ogre.GetSqueezedSquares())
	}
}

// The other way round: a creature squeezed by a move is whole after the undo.
func TestSqueezeAnUndoMakesItWholeAgain(t *testing.T) {
	t.Parallel()
	c, _ := squeezedCave(t)
	c.terrain.addWalls(grid.Square{Col: 21, Row: 5}, grid.Square{Col: 21, Row: 6})
	c.mustMove(t, c.master, "Ogro", 18, 5)
	c.mustMove(t, c.master, "Ogro", 20, 5)
	if ogre := c.who(t, c.master, "Ogro"); !squeezedOn(ogre, [2]int32{20, 5}, [2]int32{20, 6}) {
		t.Fatalf("the ogre beside the wall reads squeezed %v %v", ogre.GetSqueezed(), ogre.GetSqueezedSquares())
	}
	c.undoLast(t)
	if ogre := c.who(t, c.master, "Ogro"); ogre.GetSqueezed() || len(ogre.GetSqueezedSquares()) != 0 {
		t.Errorf("after the undo the ogre on open floor reads squeezed %v", ogre.GetSqueezedSquares())
	}
}

// The master undoing a move into a smaller space and a move out of one leaves the combat as it was, the row's space
// included.
func TestSqueezeUndoLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	c, _ := squeezedCave(t)
	c.terrain.addWalls(grid.Square{Col: 21, Row: 5}, grid.Square{Col: 21, Row: 6})
	c.mustMove(t, c.master, "Ogro", 18, 5) // a change, so that the squeezed row is written before the picture
	w := newUndoWatch(t, c.armed)
	w.run(t, "a move into a smaller space", nil, func() { c.mustMove(t, c.master, "Ogro", 20, 5) })
	c.mustMove(t, c.master, "Ogro", 20, 5)
	w.run(t, "a move out of a smaller space", nil, func() { c.mustMove(t, c.master, "Ogro", 18, 5) })
}

// The master's drop over a creature names who is in the space to the master.
func TestSqueezeTheMastersDropNamesWhoIsThere(t *testing.T) {
	t.Parallel()
	c, _ := squeezedCave(t)
	c.mustMove(t, c.master, "Toren", 9, 9)
	_, err := c.move(t, c.master, "Ogro", 8, 8)
	blocked := wantBlockedBy(t, "the drop", err, reasonOccupied)
	if !slices.Contains(blocked.GetCombatantIds(), c.id(t, "Toren")) {
		t.Errorf("combatant_ids = %v, want Toren", blocked.GetCombatantIds())
	}
}
