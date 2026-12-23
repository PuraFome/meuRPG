package space

import (
	"encoding/json"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// ReadSquares reads the squares a row keeps, [[col,row],...].
func ReadSquares(raw []byte) []grid.Square {
	var pairs [][2]int
	_ = json.Unmarshal(raw, &pairs) // a value WriteSquares wrote
	out := make([]grid.Square, len(pairs))
	for i, p := range pairs {
		out[i] = grid.Square{Col: p[0], Row: p[1]}
	}
	return out
}

// WriteSquares writes the squares as a row keeps them.
func WriteSquares(sq []grid.Square) []byte {
	pairs := make([][2]int, len(sq))
	for i, s := range sq {
		pairs[i] = [2]int{s.Col, s.Row}
	}
	body, _ := json.Marshal(pairs) // ints cannot fail to encode
	return body
}

// Faces says whether a square of an area touches a square outside it that is seen. The fog never counts a square of an
// area that blocks sight as seen, since nothing past the edge of the cloud or the wall shows, but the edge itself does.
func Faces(sq grid.Square, has, seen func(grid.Square) bool) bool {
	if !has(sq) {
		return false
	}
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			if near := (grid.Square{Col: sq.Col + dc, Row: sq.Row + dr}); near != sq && !has(near) && seen(near) {
				return true
			}
		}
	}
	return false
}
