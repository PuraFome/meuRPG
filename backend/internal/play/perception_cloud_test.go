package play

import (
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A cloud over the roller's own square blinds as the dark does (SRD 5.1, "Vision and Light": a heavily obscured
// area), and a magical Darkness is dark. A player reads the reason only when their copy of the combat shows the area.

const (
	inCloudText     = "Você está numa área que bloqueia a visão: desvantagem na Percepção"
	otherSourceText = "Outra fonte: desvantagem"
)

func TestAPerceptionCheckInACloudOrDarkness(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, spell, owner string
		hidden             bool
		base               mapsv1.LightLevel
		want               string
	}{
		{"a cloud in bright light", fogCloudKey, "Toren", false, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, inCloudText},
		{"a cloud in the dark", fogCloudKey, "Toren", false, mapsv1.LightLevel_LIGHT_LEVEL_DARK, inCloudText},
		{"a Wall of Fire in bright light", wallOfFireKey, "Toren", false, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, inCloudText},
		{"a Darkness in bright light", "spell:darkness", "Toren", false, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, inDarkText},
		{"a cloud of a caster the player does not see", fogCloudKey, "Capitão Goblin", true, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, otherSourceText},
		{"a Darkness of a caster the player does not see", "spell:darkness", "Capitão Goblin", true, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, otherSourceText},
	} {
		r := newLightRig(t)
		r.fight(t)
		r.fog(t, c.base)
		if c.hidden {
			r.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, r.id(t, c.owner))
		}
		var at [2]int32
		if err := r.h.pool.QueryRow(t.Context(), `SELECT grid_col, grid_row FROM combatants WHERE character_id = $1 AND kind = 'player'`, r.toren.GetId()).Scan(&at[0], &at[1]); err != nil {
			t.Fatalf("read Toren's square: %v", err)
		}
		r.zoneAt(t, c.spell, c.owner, grid.Square{Col: int(at[0]), Row: int(at[1])})
		roll := r.roll(t, r.caio, r.seen)
		if roll.GetMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE || len(roll.GetRoll().GetFaces()) != 2 {
			t.Errorf("%s: the roll = %v, want disadvantage", c.name, roll)
		}
		var texts []string
		for _, s := range roll.GetSources() {
			texts = append(texts, s.GetTextPt())
		}
		if !slices.Equal(texts, []string{c.want}) {
			t.Errorf("%s: the sources read %q, want %q", c.name, texts, c.want)
		}
	}
}
