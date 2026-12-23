package play

import "testing"

// Where a character that comes into a running fight stands (#1625, C15): its token's square when it is free, else
// off the map until the master places it.
//
// No creature of this tree covers more than one square, so "the whole space is free" is the one square here.

// placeTokenOn puts the character's token in the middle of a square of the 20 x 10 map.
func (a *armed) placeTokenOn(characterID string, col, row int32) {
	a.h.placeToken(a.mapID, characterID, int((2*col+1)*10000/(2*gridColumns)), int((2*row+1)*10000/(2*10)))
}

func TestLateJoinStandsOnItsTokenWhenTheSquareIsFree(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		col, row int32
		placed   bool
	}{
		"free":                     {12, 6, true},
		"taken by another's piece": {4, 3, false}, // the goblin's
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			a.placeTokenOn(a.bri.GetId(), tc.col, tc.row)
			e := a.lateParty(t)
			a.mustJoinLate(t, e, a.bri)
			c := byLabel(t, a.get(t, a.master), "Brisa")
			if c.GetPlaced() != tc.placed || tc.placed && (c.GetCol() != tc.col || c.GetRow() != tc.row) {
				t.Errorf("Brisa placed %v at (%d, %d), want placed %v at (%d, %d)", c.GetPlaced(), c.GetCol(), c.GetRow(), tc.placed, tc.col, tc.row)
			}
		})
	}
}
