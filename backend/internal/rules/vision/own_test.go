package vision

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// TestOwnObscurity: what the light on the viewer's own square does to its Perception (SRD 5.1, "Vision and Light").
func TestOwnObscurity(t *testing.T) {
	t.Parallel()
	g := grid.Grid{Columns: 3, Rows: 1}
	here := grid.Square{Col: 1}
	magic := grid.NewLayer(g)
	magic.Set(here.Col, here.Row, true)
	dark := Senses{DarkvisionFt: 60}
	for _, c := range []struct {
		name   string
		base   grid.Light
		magic  *grid.Layer
		senses Senses
		want   Obscurity
	}{
		{"bright", grid.Bright, nil, Senses{}, ObscurityNone},
		{"dim", grid.Dim, nil, Senses{}, ObscurityDim},
		{"dim with darkvision", grid.Dim, nil, dark, ObscurityNone},
		{"dim with truesight", grid.Dim, nil, Senses{TruesightFt: 30}, ObscurityNone},
		{"dim with devil's sight", grid.Dim, nil, Senses{DevilsSightFt: 120}, ObscurityDim},
		{"dim with blindsight", grid.Dim, nil, Senses{BlindsightFt: 10}, ObscurityNone},
		{"dark", grid.Dark, nil, Senses{}, ObscurityDark},
		{"dark with darkvision", grid.Dark, nil, dark, ObscurityDim},
		{"dark with blindsight", grid.Dark, nil, Senses{BlindsightFt: 10}, ObscurityNone},
		{"dark with truesight", grid.Dark, nil, Senses{TruesightFt: 30}, ObscurityNone},
		{"dark with devil's sight", grid.Dark, nil, Senses{DevilsSightFt: 120}, ObscurityNone},
		{"magical darkness with darkvision", grid.Bright, magic, dark, ObscurityDark},
		{"magical darkness with devil's sight", grid.Bright, magic, Senses{DevilsSightFt: 120}, ObscurityNone},
	} {
		lit, err := Compile(Scene{Grid: g, Base: c.base, MagicDark: c.magic})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := lit.OwnObscurity(Viewer{At: here, Senses: c.senses}); got != c.want {
			t.Errorf("%s: obscurity = %v, want %v", c.name, got, c.want)
		}
	}
}
