package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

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

// The rules of a teleport stay on the cast's line when a trap on the landing square writes a line of its own.
func TestIssue1258_ATeleportOntoATrapKeepsItsRulesOnTheCast(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, newMistyCave(t))
	r.trap(t, "Fosso Dourado", 5, 7, pit("1d6"))
	r.areaFight(t)
	call := func(confirmed ...playv1.MasterRule) error {
		_, err := r.castArea(t, r.master, "Pensantus", mistyStep, slotOfLevel(2), nil, nil,
			confirmingCast(func(c *playv1.CastSpellRequest) { c.Destination = at(5, 7) }, confirmed)) // 35 ft
		return err
	}
	wantMasterWarned(t, "Misty Step 35 ft", call(), brk(ruleSpellRange, 5, ""))
	r.h.roller.queue(4)
	if err := call(ruleSpellRange); err != nil {
		t.Fatalf("the confirmed cast error = %v", err)
	}
	if n := len(r.trapDamages(t)); n != 1 {
		t.Fatalf("the trap damages = %d, want the pit to have fired", n)
	}
	wantKept(t, "the master", r.loggedRules(t, r.master, r.get(t, r.master)), ruleSpellRange)
}
