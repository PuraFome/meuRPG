package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// On a map, a combatant with no square chooses targets from nobody (#1904). No database.
func TestNoSquareOnAMapListsNoTarget(t *testing.T) {
	t.Parallel()
	col, row := int32(1), int32(1)
	who := playdb.Combatant{ID: "lost", Kind: kindNPC}
	cs := []playdb.Combatant{who, {ID: "there", Kind: kindNPC, GridCol: &col, GridRow: &row}}
	board := grid.Terrain{Grid: grid.Grid{Columns: 20, Rows: 10}}
	master := combatViewer{master: true}

	if got := targetsFor(board, cs, who, master, 30, targetScope{ownCaster: true}); len(got) != 0 {
		t.Errorf("targets of an attack or action = %v, want none", got)
	}
	if got := targetsFor(board, cs, who, master, 30, targetScope{theatre: true}); len(got) != 1 {
		t.Errorf("targets without a map = %v, want the other one", got)
	}
	ranged := link.Spell{Key: "spell:x", RangeKind: rules.RangeRanged, RangeFt: 30}
	if got := spellTargetList(board, cs, who, master, ranged, false); len(got) != 0 {
		t.Errorf("targets of a spell = %v, want none", got)
	}
	self := link.Spell{Key: "spell:y", RangeKind: rules.RangeSelf}
	if got := spellTargetList(board, cs, who, master, self, false); len(got) != 1 || got[0].GetCombatantId() != who.ID {
		t.Errorf("targets of a spell that stays on the caster = %v, want the caster", got)
	}

	save := &rulesv1.AttackOption{Attack: &rulesv1.Attack{Key: "spell:z", SaveDc: 13}, Enabled: true}
	res := &playv1.GetTurnOptionsResponse{Options: &rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{save}}}
	d := &encounterData{enc: playdb.Encounter{MapID: new("map")}, cs: cs}
	listAttackTargets(res, d, master, who, board, turnModes{})
	if save.GetEnabled() || save.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_NO_VALID_TARGET {
		t.Errorf("an attack with a saving throw: enabled %v, reason %v; want off with NO_VALID_TARGET", save.GetEnabled(), save.GetReason())
	}
}
