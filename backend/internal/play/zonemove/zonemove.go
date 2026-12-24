// Package zonemove is the arithmetic of moving, by hand, the area a spell keeps: how far past its range a square is,
// where it stops and whom it runs into, what a preview answers, and what the undo puts back in the form an event
// keeps it.
package zonemove

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PastRange is how many feet the square to is past the range of one move from from: 0 within it.
func PastRange(rangeFt int, from, to grid.Square) int { return max(grid.RangeFt(from, to)-rangeFt, 0) }

// Place is where an area stood: its origin, its squares and the turn it last caught each creature on.
type Place struct {
	Zone string `json:"zone_id"`
	Col  int    `json:"col"`
	Row  int    `json:"row"`
	// Runs are the squares as [row, first column, last column], so that a large area fits in an event.
	Runs  [][3]int          `json:"runs,omitempty"`
	Marks map[string]string `json:"marks,omitempty"`
	// Members is who was in an area of a combat without a map, which has no square; nil on a map.
	Members *zonedef.Members `json:"members,omitempty"`
}

// At is the place of an area that covers the squares, in their order.
func At(zoneID string, origin grid.Square, squares []grid.Square, marks map[string]string) Place {
	p := Place{Zone: zoneID, Col: origin.Col, Row: origin.Row, Marks: marks}
	for _, sq := range squares {
		if n := len(p.Runs); n > 0 && p.Runs[n-1][0] == sq.Row && p.Runs[n-1][2]+1 == sq.Col {
			p.Runs[n-1][2] = sq.Col
			continue
		}
		p.Runs = append(p.Runs, [3]int{sq.Row, sq.Col, sq.Col})
	}
	return p
}

// Origin is the point of origin of the area.
func (p Place) Origin() grid.Square { return grid.Square{Col: p.Col, Row: p.Row} }

// Squares are the squares the area covered.
func (p Place) Squares() []grid.Square {
	var out []grid.Square
	for _, r := range p.Runs {
		for col := r[1]; col <= r[2]; col++ {
			out = append(out, grid.Square{Col: col, Row: r[0]})
		}
	}
	return out
}
