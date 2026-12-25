package sight

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

func TestHaze(t *testing.T) {
	t.Parallel()
	g := grid.Grid{Columns: 8, Rows: 1}
	at := func(col int) grid.Space { return grid.Space{At: grid.Square{Col: col}} }
	between := []grid.Square{{Col: 3}}
	for _, tc := range []struct {
		name         string
		clouds, dark []grid.Square
		senses       vision.Senses
		want         bool
	}{
		{name: "a cloud between the two", clouds: between},
		{name: "a cloud and truesight", clouds: between, senses: vision.Senses{TruesightFt: 120}},
		{name: "a cloud and blindsight", clouds: between, senses: vision.Senses{BlindsightFt: 60}, want: true},
		{name: "a Darkness between is no wall to what lies beyond", dark: between, want: true},
		{name: "a Darkness over the subject", dark: []grid.Square{{Col: 6}}, senses: vision.Senses{DarkvisionFt: 60}},
		{name: "a Darkness and Devil's Sight", dark: []grid.Square{{Col: 6}}, senses: vision.Senses{DevilsSightFt: 120}, want: true},
		{name: "a square outside the map counts for nothing", clouds: []grid.Square{{Col: 20}}, want: true},
	} {
		if got := NewHaze(g, tc.clouds, tc.dark)(at(0), at(6), tc.senses); got != tc.want {
			t.Errorf("%s: seen %v, want %v", tc.name, got, tc.want)
		}
	}
	if NewHaze(g, nil, nil) != nil {
		t.Error("a map with no cloud and no Darkness has a haze")
	}
}
