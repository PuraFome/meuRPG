package play

import "testing"

// #1258 on the routes past the listed targets. These tests need the database (MEURPG_TEST_DATABASE_URL).

func TestIssue1258_TheMastersAreaPreviewPastTheRangeIsNotRefused(t *testing.T) {
	t.Parallel()
	a, _ := rangeFight(t, 3)
	c := &cave{armed: a}
	pv, err := c.preview(t, a.master, npcMage, fireball, slotOfLevel(3), at(41, 5), nil) // 200 ft
	if err != nil {
		t.Fatalf("PreviewSpellArea() error = %v", err)
	}
	if o := pv.GetOrigin(); o.GetCol() != 41 || o.GetRow() != 5 {
		t.Errorf("origin = %v, want the point the master chose", o)
	}
}
