package zonedef

import (
	"slices"
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestSquaresOfJSON(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw  string
		want []grid.Square
	}{
		{`[[3,4],[0,7]]`, []grid.Square{{Col: 3, Row: 4}, {Col: 0, Row: 7}}},
		{`[]`, nil},
		{``, nil},
	} {
		if got := SquaresOfJSON([]byte(tc.raw)); !slices.Equal(got, tc.want) {
			t.Errorf("SquaresOfJSON(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestSquaresToJSON(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   []grid.Square
		want string
	}{
		{[]grid.Square{{Col: 3, Row: 4}, {Col: 0, Row: 7}}, `[[3,4],[0,7]]`},
		{nil, `[]`},
	} {
		if got := string(SquaresToJSON(tc.in)); got != tc.want {
			t.Errorf("SquaresToJSON(%v) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestRoundsLeft(t *testing.T) {
	t.Parallel()
	ten := int32(10)
	for _, tc := range []struct {
		ends        *int32
		round, want int32
	}{{nil, 3, 0}, {&ten, 1, 9}, {&ten, 10, 0}, {&ten, 12, 0}} {
		if got := RoundsLeft(tc.ends, tc.round); got != tc.want {
			t.Errorf("RoundsLeft(%v, %d) = %d, want %d", tc.ends, tc.round, got, tc.want)
		}
	}
}

func TestShapeProto(t *testing.T) {
	t.Parallel()
	for in, want := range map[grid.Shape]rulesv1.SpellAreaShape{
		grid.ShapeCone:     rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CONE,
		grid.ShapeCube:     rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CUBE,
		grid.ShapeCylinder: rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CYLINDER,
		grid.ShapeLine:     rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_LINE,
		grid.ShapeSphere:   rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_SPHERE,
		grid.Shape(""):     rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_UNSPECIFIED,
	} {
		if got := ShapeProto(in); got != want {
			t.Errorf("ShapeProto(%v) = %v, want %v", in, got, want)
		}
	}
}
