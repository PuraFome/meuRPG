package sight

import (
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// Haze says whether the senses of a creature that stands on from see any square of to, on a map without fog: there
// painted light, the base light and walls count for nothing. A cloud between or over the two is in the way; a magical
// Darkness covers who stands in it and hides nothing beyond it, as on a fog map. It is nil for a map with neither, where
// nothing is in the way.
type Haze func(from, to grid.Space, senses vision.Senses) bool

// NewHaze is the Haze of the squares of the clouds and of the magical darkness on the map of the grid g.
func NewHaze(g grid.Grid, clouds, dark []grid.Square) Haze {
	if len(clouds)+len(dark) == 0 {
		return nil
	}
	lit, err := vision.Compile(vision.Scene{Grid: g, Base: grid.Bright, Clouds: layer(g, clouds), MagicDark: layer(g, dark)})
	if err != nil {
		return nil // a combat with no grid has no squares to cover
	}
	return func(from, to grid.Space, senses vision.Senses) bool {
		return grid.AnyPair(from, to, func(a, b grid.Square) bool { return lit.CanSee(vision.Viewer{At: a, Senses: senses}, b) })
	}
}

// layer is the squares as a layer of the grid, without the ones outside it.
func layer(g grid.Grid, squares []grid.Square) *grid.Layer {
	l := grid.NewLayer(g)
	for _, sq := range squares {
		l.Set(sq.Col, sq.Row, true)
	}
	return l
}
