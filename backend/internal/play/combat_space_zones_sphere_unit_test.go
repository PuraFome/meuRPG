package play

import (
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The sphere and the lists of an area read every square a creature takes (#973, #1404).

// encounterReason is the reason of a refusal of the combat.
func encounterReason(err error) playv1.EncounterBlockedReason {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED
	}
	for _, d := range ce.Details() {
		if v, e := d.Value(); e == nil {
			if b, ok := v.(*playv1.EncounterBlocked); ok {
				return b.GetReason()
			}
		}
	}
	return playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED
}

// The preview of a sphere cast names a big creature with any square near it, and a square it holds is not free.
func TestSpaceZonesASphereReadsTheWholeSpace(t *testing.T) {
	t.Parallel()
	mage := spaceFighter("mage", "medium", 0, 5)
	ogre := spaceFighter("ogre", "large", 6, 4) // columns 6 and 7, rows 4 and 5
	cs := []playdb.Combatant{mage, ogre}
	sp := link.Spell{Key: "spell:flaming-sphere", ZoneLaid: true, RangeKind: rules.RangeRanged, RangeFt: 60, AreaShape: "sphere", AreaSizeFt: 5, SaveAbility: "dex"}
	master := combatViewer{master: true}
	plan := func(col, row int) areaPlan {
		t.Helper()
		p, err := planShown(areaInput{v: master, cs: cs, caster: mage, sp: sp, choice: areaChoice{origin: &grid.Square{Col: col, Row: row}}},
			grid.Terrain{Grid: grid.Grid{Columns: 20, Rows: 20}})
		if err != nil {
			t.Fatalf("planShown: %v", err)
		}
		return p
	}
	// Only the ogre's far column is one square from (8, 5).
	p := plan(8, 5)
	out := previewResponse(p, sp, mage, master)
	if len(out.GetTargets()) != 1 || out.GetTargets()[0].GetCombatantId() != "ogre" || out.GetTargets()[0].GetDistanceFt() != 5 {
		t.Errorf("targets = %v, want the ogre once, 5 feet away", out.GetTargets())
	}
	// A creature the player does not see is still reached (it may be protected), and is not named to them.
	unseen := combatViewer{unseen: map[string]bool{"ogre": true}}
	hid, err := planShown(areaInput{v: unseen, cs: cs, caster: mage, sp: sp, choice: areaChoice{origin: &grid.Square{Col: 8, Row: 5}}},
		grid.Terrain{Grid: grid.Grid{Columns: 20, Rows: 20}})
	if err != nil || len(hid.targets) != 1 || len(previewResponse(hid, sp, mage, unseen).GetTargets()) != 0 {
		t.Errorf("targets = %v, %v, want the unseen ogre reached and not named", hid.targets, err)
	}
	p = plan(7, 5)
	if err := p.takeFreeSquare(cs, master); encounterReason(err) != playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED {
		t.Errorf("takeFreeSquare on the ogre's far square = %v, want SQUARE_OCCUPIED", err)
	}
	st := standers(cs, master, master)
	if !slices.ContainsFunc(st[1].At.Squares(), func(sq grid.Square) bool { return sq == grid.Square{Col: 7, Row: 5} }) {
		t.Errorf("standers = %+v, want the ogre's whole space", st)
	}
}
