package play

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// turnOptionsRoster counts the reads of a character's turn options (the heavy part of a combatant's kit).
type turnOptionsRoster struct {
	CombatRoster
	turnOptions map[string]int
}

func (r *turnOptionsRoster) CombatTurnOptions(ctx context.Context, tx pgx.Tx, campaignID, characterID string, turn link.Turn) (*rulesv1.TurnOptions, error) {
	r.turnOptions[characterID]++
	return r.CombatRoster.CombatTurnOptions(ctx, tx, campaignID, characterID, turn)
}

// A roll loads no kit (turn options, vitals) for a combatant of the roller's own side whose reaction stats do not show
// Cutting Words with the switch for allies on: its stats are read alone first. With the old order, kitOf ran for every
// ally and read each one's turn options.
func TestCuttingWindowsReadNoTurnOptionsOfAnAllyWithoutCuttingWordsForAllies(t *testing.T) {
	t.Parallel()
	// Brisa is a Lore bard of the roller's side with Cutting Words and "Perguntar" at "todos"; her switch for allies is off (the default),
	// so it is the only thing that skips her.
	a, e := allyFight(t, newAllyPlan(charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL))
	roster := &turnOptionsRoster{CombatRoster: a.h.svc.roster, turnOptions: map[string]int{}}
	a.h.svc.roster = roster
	toren := a.id(t, "Toren")
	a.coreInTx(t, e.GetId(), func(ctx context.Context, c *combatTx) error {
		cs, err := listCombatants(ctx, c)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(cs, func(r playdb.Combatant) bool { return r.ID == toren })
		specs, err := a.h.svc.cuttingWindows(ctx, c, cs, cs[i], "attack", windowTrigger{Actor: toren})
		if len(specs) != 0 {
			t.Errorf("a bard whose switch for allies is off opened %d Cutting Words windows", len(specs))
		}
		return err
	})
	ids := map[string]string{"Pensantus": a.pens.GetId(), "Brisa": a.bri.GetId()}
	for _, name := range []string{"Pensantus", "Brisa"} {
		if n := roster.turnOptions[ids[name]]; n != 0 {
			t.Errorf("%s (an ally of the roller, switch off) had its turn options read %d times in a roll, want 0", name, n)
		}
	}
}
