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

// hiddenAreaCase is a character with an area of a hidden caster over them, beside what their player is shown.
type hiddenAreaCase struct {
	name, spell, shown string
	base               mapsv1.LightLevel
	outOfCombat        bool
	want, master       string
}

// lay puts the case's areas down: the hidden one on Toren's square, or on a far one when Toren is out of the combat.
func (c hiddenAreaCase) lay(t *testing.T, r *lightRig) {
	t.Helper()
	r.fight(t)
	r.fog(t, c.base)
	r.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, r.id(t, "Capitão Goblin"))
	var col, row int
	if err := r.h.pool.QueryRow(t.Context(), `SELECT grid_col, grid_row FROM combatants WHERE character_id = $1 AND kind = 'player'`, r.toren.GetId()).Scan(&col, &row); err != nil {
		t.Fatalf("read Toren's square: %v", err)
	}
	at := grid.Square{Col: col, Row: row}
	if c.outOfCombat {
		r.execSQL(t, `DELETE FROM combatants WHERE id = $1`, r.id(t, "Toren"))
		at = grid.Square{Col: 1, Row: 1}
	}
	r.zoneAt(t, c.spell, "Capitão Goblin", at)
	if c.shown != "" {
		r.zoneAt(t, c.shown, "Toren", at)
	}
}

// An area the player is not shown changes the reason they read only when it is what gives the disadvantage.
func TestAHiddenAreaIsNotTheReasonWhenTheCharacterAlreadyKnowsOne(t *testing.T) {
	t.Parallel()
	dim, dark := mapsv1.LightLevel_LIGHT_LEVEL_DIM, mapsv1.LightLevel_LIGHT_LEVEL_DARK
	for _, c := range []hiddenAreaCase{
		{name: "dim and a hidden cloud", spell: fogCloudKey, base: dim, want: inDimText, master: inCloudText},
		{name: "dark and a hidden Darkness", spell: "spell:darkness", base: dark, want: inDarkText, master: inDarkText},
		{name: "a shown cloud and a hidden Darkness", spell: "spell:darkness", shown: fogCloudKey, base: dim, want: inCloudText, master: inCloudText},
		{name: "a shown Darkness and a hidden cloud", spell: fogCloudKey, shown: "spell:darkness", base: dim, want: inDarkText, master: inCloudText},
		{name: "a hidden area far from a character out of the combat", spell: "spell:darkness", base: dark, outOfCombat: true, want: inDarkText, master: inDarkText},
	} {
		r := newLightRig(t)
		c.lay(t, r)
		roll := r.roll(t, r.caio, r.seen)
		var texts []string
		for _, s := range roll.GetSources() {
			texts = append(texts, s.GetTextPt())
		}
		if !slices.Equal(texts, []string{c.want}) {
			t.Errorf("%s: the scene's sources read %q, want %q", c.name, texts, c.want)
		}
		ask := r.mustRequestGroup(t, func(q *playv1.RequestGroupCheckRequest) {
			q.SkillKey, q.CharacterIds, q.Group = perceiveKey, []string{r.toren.GetId()}, new(false)
		})
		option := r.groupView(t, r.master).GetMembers()[0].GetMasterOption()
		if got := noteLabels(option.GetNotes()); !slices.Equal(got, []string{c.master}) {
			t.Errorf("%s: the master reads %q before the roll, want %q", c.name, got, c.master)
		}
		if _, err := r.rollGroupWith(t, r.caio, ask.GetId(), rollIn()); err != nil {
			t.Fatalf("%s: RollGroupCheck() error = %v", c.name, err)
		}
		for who, want := range map[*user]string{r.caio: c.want, r.master: c.master} {
			got := noteLabels(r.groupView(t, who).GetMembers()[0].GetRoll().GetNotes())
			if !slices.Equal(got, []string{want}) {
				t.Errorf("%s: the notes of the group roll read %q, want %q", c.name, got, want)
			}
		}
	}
}
