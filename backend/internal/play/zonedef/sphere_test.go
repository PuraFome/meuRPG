package zonedef

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

const sphereKey = "spell:flaming-sphere"

func TestTheFlamingSphereRow(t *testing.T) {
	t.Parallel()
	d, ok := Of(sphereKey)
	if !ok {
		t.Fatalf("Of(%s) finds no row", sphereKey)
	}
	got := []any{d.Kind, d.Shape, d.SizeFt, d.Save, d.NearFt, d.OnTurnEnd, d.OnEnter, d.OnStart, d.OnCast, d.SparesAllies, d.KeepsCastHits}
	want := []any{Damage, grid.ShapeSphere, 5, "dex", 5, true, false, false, false, false, false}
	if !slices.Equal(got, want) {
		t.Errorf("kind, shape, size, save, near, the triggers and the spared = %v, want %v", got, want)
	}
	if d.Placement != playv1.AreaPlacement_AREA_PLACEMENT_POINT || d.Movement != playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_BONUS_ACTION || d.MoveRangeFt != 30 {
		t.Errorf("placement %v, movement %v, range %d; want a point, a bonus action, 30 ft", d.Placement, d.Movement, d.MoveRangeFt)
	}
}

// The dice are the cast's (2d6 and one more for each slot above the 2nd, from the spell), and the size never grows.
func TestTheFlamingSphereKeepsItsSizeAndTakesItsDiceFromTheCast(t *testing.T) {
	t.Parallel()
	d, ok := Of(sphereKey)
	if !ok {
		t.Fatalf("Of(%s) finds no row", sphereKey)
	}
	if d.Dice != "" || d.DType != "" || !d.Burns() {
		t.Errorf("dice %q %q, burns %v; want the cast's own dice", d.Dice, d.DType, d.Burns())
	}
	if got := d.SizeAt(2, 5); got != 5 {
		t.Errorf("SizeAt(2, 5) = %d, want 5", got)
	}
}

func TestTheFlamingSphereCastCatchesAndCalls(t *testing.T) {
	t.Parallel()
	d, ok := Of(sphereKey)
	if !ok {
		t.Fatalf("Of(%s) finds no row", sphereKey)
	}
	if keeps, none := CastOf(link.Spell{Key: sphereKey}); !keeps || !none {
		t.Errorf("CastOf = %v, %v; want a zone whose cast hits nobody", keeps, none)
	}
	if !d.HasNear() {
		t.Error("HasNear() = false, want the near group")
	}
	if got := d.CatchKeys(); !slices.Equal(got, []string{"turn_end"}) {
		t.Errorf("CatchKeys() = %v, want turn_end", got)
	}
	master := d.Notes(true)
	for _, call := range []string{"master_ignites", "master_sphere_light"} {
		if !slices.Contains(master, call) {
			t.Errorf("the master's notes = %v, want %s", master, call)
		}
		if slices.Contains(d.Notes(false), call) {
			t.Errorf("a player's notes hold %s", call)
		}
	}
}
