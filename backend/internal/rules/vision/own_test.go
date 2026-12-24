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
		cloud  *grid.Layer
		senses Senses
		want   Obscurity
	}{
		{"bright", grid.Bright, nil, nil, Senses{}, ObscurityNone},
		{"dim", grid.Dim, nil, nil, Senses{}, ObscurityDim},
		{"dim with darkvision", grid.Dim, nil, nil, dark, ObscurityNone},
		{"dim with truesight", grid.Dim, nil, nil, Senses{TruesightFt: 30}, ObscurityNone},
		{"dim with devil's sight", grid.Dim, nil, nil, Senses{DevilsSightFt: 120}, ObscurityDim},
		{"dim with blindsight", grid.Dim, nil, nil, Senses{BlindsightFt: 10}, ObscurityNone},
		{"dark", grid.Dark, nil, nil, Senses{}, ObscurityDark},
		{"dark with darkvision", grid.Dark, nil, nil, dark, ObscurityDim},
		{"dark with blindsight", grid.Dark, nil, nil, Senses{BlindsightFt: 10}, ObscurityNone},
		{"dark with truesight", grid.Dark, nil, nil, Senses{TruesightFt: 30}, ObscurityNone},
		{"dark with devil's sight", grid.Dark, nil, nil, Senses{DevilsSightFt: 120}, ObscurityNone},
		{"magical darkness with darkvision", grid.Bright, magic, nil, dark, ObscurityDark},
		{"magical darkness with devil's sight", grid.Bright, magic, nil, Senses{DevilsSightFt: 120}, ObscurityNone},
		{"a cloud in bright light", grid.Bright, nil, magic, Senses{}, ObscurityCloud},
		{"a cloud in the dark", grid.Dark, nil, magic, Senses{}, ObscurityCloud},
		{"a cloud over magical darkness", grid.Bright, magic, magic, Senses{}, ObscurityCloud},
		{"a cloud with truesight", grid.Bright, nil, magic, Senses{TruesightFt: 30}, ObscurityCloud},
		{"a cloud with devil's sight", grid.Bright, nil, magic, Senses{DevilsSightFt: 120}, ObscurityCloud},
		{"a cloud with blindsight", grid.Bright, nil, magic, Senses{BlindsightFt: 10}, ObscurityNone},
	} {
		lit, err := Compile(Scene{Grid: g, Base: c.base, MagicDark: c.magic, Clouds: c.cloud})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := lit.OwnObscurity(Viewer{At: here, Senses: c.senses}); got != c.want {
			t.Errorf("%s: obscurity = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestTold: the reason a player reads is what obscures them without the areas they are not shown, when anything does.
func TestTold(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name               string
		holds, shown, told Obscurity
		ofHidden           bool
	}{
		{"nothing", ObscurityNone, ObscurityNone, ObscurityNone, false},
		{"all of it shown", ObscurityCloud, ObscurityCloud, ObscurityCloud, false},
		{"dim light under a hidden cloud", ObscurityCloud, ObscurityDim, ObscurityDim, false},
		{"a shown Darkness under a hidden cloud", ObscurityCloud, ObscurityDark, ObscurityDark, false},
		{"only a hidden area", ObscurityDark, ObscurityNone, ObscurityDark, true},
	} {
		if told, ofHidden := Told(c.holds, c.shown); told != c.told || ofHidden != c.ofHidden {
			t.Errorf("%s: Told() = %v, %v; want %v, %v", c.name, told, ofHidden, c.told, c.ofHidden)
		}
	}
}
