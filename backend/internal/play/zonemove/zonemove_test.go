package zonemove_test

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestPastRange(t *testing.T) {
	t.Parallel()
	from := grid.Square{Col: 18, Row: 7}
	if got := zonemove.PastRange(60, from, grid.Square{Col: 6, Row: 7}); got != 0 {
		t.Errorf("PastRange(60 ft away) = %d, want 0", got)
	}
	if got := zonemove.PastRange(60, from, grid.Square{Col: 3, Row: 7}); got != 15 {
		t.Errorf("PastRange(75 ft away) = %d, want 15", got)
	}
}

func TestAPlaceKeepsTheSquaresInOrder(t *testing.T) {
	t.Parallel()
	squares := []grid.Square{{Col: 2, Row: 1}, {Col: 3, Row: 1}, {Col: 6, Row: 1}, {Col: 2, Row: 2}}
	p := zonemove.At("z", squares[0], squares, nil)
	if got := p.Squares(); !slices.Equal(got, squares) {
		t.Errorf("Squares() = %v, want %v", got, squares)
	}
	if len(p.Runs) != 3 {
		t.Errorf("%d runs, want 3", len(p.Runs))
	}
}
