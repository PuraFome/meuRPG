package play

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/advantage"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A corridor one square wide on row 5: a Large creature stored on (5, 5) holds (5, 5) and (6, 5).
func squeezeCorridor() grid.Terrain {
	g := grid.Grid{Columns: 12, Rows: 12}
	walls := grid.NewLayer(g)
	for col := range g.Columns {
		walls.Set(col, 4, true)
		walls.Set(col, 6, true)
	}
	return grid.Terrain{Grid: g, Walls: walls}
}

func TestSpaceSqueezeIsReadFromTheRow(t *testing.T) {
	t.Parallel()
	ogre := spaceFighter("ogre", "large", 5, 5)
	ogre.SpaceOff = space.Stored(squeezeCorridor(), grid.SizeLarge, grid.Square{Col: 5, Row: 5}, false)
	rider := spaceFighter("rider", "medium", 5, 5)
	rider.MountedOnID, rider.SpaceOff = &ogre.ID, ogre.SpaceOff
	held := []grid.Square{{Col: 5, Row: 5}, {Col: 6, Row: 5}}
	moved := spaceFighter("ogre", "large", 6, 5)
	moved.SpaceOff = ogre.SpaceOff // worked out for (5, 5): on another square it says nothing
	huge := ogre
	huge.Size = "huge"
	cs := []playdb.Combatant{ogre, rider}
	for name, tc := range map[string]struct {
		got  grid.Space
		want int
	}{
		"this square":      {spaceOf(cs, ogre), 2},
		"the rider":        {spaceOf(cs, rider), 2},
		"seen":             {spreadOf(cs, ogre, false), 2},
		"the rider seen":   {spreadOf(cs, rider, false), 2},
		"another square":   {spaceOf(cs, moved), 4},
		"another side":     {spaceOf([]playdb.Combatant{huge}, huge), 9},
		"moved in the get": {spaceOf(cs, ogre).MoveTo(grid.Square{Col: 6, Row: 5}), 4},
	} {
		if n := len(tc.got.Squares()); n != tc.want {
			t.Errorf("%s: %d squares, want %d", name, n, tc.want)
		}
	}
	if got := spaceOf(cs, ogre).Squares(); !slices.Equal(got, held) {
		t.Errorf("held = %v, want %v", got, held)
	}
}

// The sun shines on every square of the whole space, walls included.
func TestSpaceSqueezeLeavesSunlightWhole(t *testing.T) {
	t.Parallel()
	ogre := spaceFighter("ogre", "large", 5, 5)
	ogre.SpaceOff = space.Stored(squeezeCorridor(), grid.SizeLarge, grid.Square{Col: 5, Row: 5}, false)
	sun := sunlight{on: true, squaresOnly: true, squares: map[grid.Square]bool{{Col: 5, Row: 6}: true}, cs: []playdb.Combatant{ogre}}
	if !sun.lit(ogre) {
		t.Error("the sun on a wall square of the ogre's space does not light it")
	}
}

// The facts of a squeezing creature make the sources, and the sources their sentences.
func TestSpaceSqueezeMakesTheSourcesAndSentences(t *testing.T) {
	t.Parallel()
	ogre := spaceFighter("ogre", "large", 5, 5)
	ogre.SpaceOff = space.Stored(squeezeCorridor(), grid.SizeLarge, grid.Square{Col: 5, Row: 5}, false)
	facts := creatureFacts(ogre, nil, link.Traits{})
	if !facts.Squeezed {
		t.Fatal("creatureFacts does not say the ogre squeezes")
	}
	ctx := advantage.TextContext{Self: true, Target: "Ogro"}
	words := func(sources []combat.Source) []string {
		var out []string
		for _, src := range sources {
			out = append(out, ctx.Sentence(src))
		}
		return out
	}
	other := combat.Creature{}
	for name, tc := range map[string]struct {
		got  []combat.Source
		want string
	}{
		"its attack": {combat.AttackMode(combat.AttackScene{Attacker: facts, Target: other}).Sources, "Espremido: desvantagem nos ataques"},
		"against it": {combat.AttackMode(combat.AttackScene{Attacker: other, Target: facts}).Sources, "Alvo espremido: vantagem"},
		"its save":   {combat.SaveMode(combat.SaveScene{Creature: facts, Ability: "dex"}), "Espremido: desvantagem em testes de resistência de Destreza"},
	} {
		if got := words(tc.got); !slices.Contains(got, tc.want) {
			t.Errorf("%s: sentences = %q, want %q", name, got, tc.want)
		}
	}
}

// A creature behind the wall of the squeezed space is measured and covered against the squares it holds.
func TestSpaceSqueezeMeasuresTheHeldSquares(t *testing.T) {
	t.Parallel()
	g := grid.Grid{Columns: 12, Rows: 12}
	walls := grid.NewLayer(g)
	walls.Set(6, 5, true)
	walls.Set(6, 6, true)
	terrain := grid.Terrain{Grid: g, Walls: walls}
	ogre := spaceFighter("ogre", "large", 5, 5)
	foe := spaceFighter("foe", "medium", 8, 5)
	cs := []playdb.Combatant{ogre, foe}
	whole, _ := distanceFt(cs, foe, ogre)
	cs[0].SpaceOff = space.Stored(terrain, grid.SizeLarge, grid.Square{Col: 5, Row: 5}, false)
	held, _ := distanceFt(cs, foe, cs[0])
	if whole != 10 || held != 15 {
		t.Errorf("distance = %d whole and %d squeezed, want 10 and 15", whole, held)
	}
	if got := coverAgainst(terrain, foe, cs[0], cs).degree; got != grid.CoverTotal {
		t.Errorf("cover of the squeezed ogre behind the wall = %v, want total", got)
	}
}
